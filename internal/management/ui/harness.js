const el = (id) => document.getElementById(id);
const base = "/api/v1";
let session;
let stream;
let cursor;

function serverFetch(path, options = {}, credential = session) {
  const headers = new Headers(options.headers);
  headers.set("X-Stresswire-Browser", "1");
  if (credential) headers.set("Authorization", "StresswireSession " + credential);
  return fetch(base + path, {
    ...options, headers, credentials: "omit", mode: "same-origin", redirect: "error",
  });
}

function clearSession(message) {
  stream?.abort();
  stream = undefined;
  session = undefined;
  el("commands").disabled = true;
  el("session-status").textContent = message;
  el("stream-status").textContent = "Stream disconnected";
  el("result").textContent = "";
  el("event").textContent = "";
}

async function json(response) {
  const value = await response.json();
  if (!response.ok) throw new Error(value.error?.message ?? "Management request failed");
  return value.data;
}

async function manage(path, options) {
  const response = await serverFetch(path, options);
  if (response.status === 401) {
    clearSession("Session expired or revoked");
    return;
  }
  el("result").textContent = JSON.stringify(await json(response), null, 2);
}

function ingestFrame(frame) {
  let kind;
  let id;
  let data;
  for (const line of frame.split("\n")) {
    if (line.startsWith("id: ")) id = line.slice(4);
    if (line.startsWith("event: ")) kind = line.slice(7);
    if (line.startsWith("data: ")) data = JSON.parse(line.slice(6));
  }
  if (id) cursor = id;
  if (kind === "ready") {
    el("stream-status").textContent = "Stream connected";
  } else if (kind === "reset" || kind === "gap") {
    el("event").textContent = "";
    el("stream-status").textContent = kind === "reset"
      ? "Stream reset: " + data.reason
      : "Events overwritten: " + data.first_missing + "–" + data.last_missing;
  } else if (kind) {
    el("event").textContent = JSON.stringify(data, null, 2);
  }
}

async function connect(signal, credential) {
  while (!signal.aborted) {
    try {
      const headers = new Headers({ Accept: "text/event-stream" });
      if (cursor) headers.set("Last-Event-ID", cursor);
      const response = await serverFetch("/events/stream", { headers, signal }, credential);
      if (response.status === 401 && !signal.aborted) {
        clearSession("Session expired or revoked");
        return;
      }
      if (!response.ok || !response.headers.get("Content-Type")?.startsWith("text/event-stream")) {
        await response.body?.cancel();
        throw new Error("Stream unavailable");
      }
      let buffer = "";
      for await (const chunk of response.body.pipeThrough(new TextDecoderStream())) {
        if (signal.aborted) return;
        buffer += chunk;
        let boundary;
        while ((boundary = buffer.indexOf("\n\n")) !== -1) {
          ingestFrame(buffer.slice(0, boundary));
          buffer = buffer.slice(boundary + 2);
        }
        if (buffer.length > 65536) throw new Error("Event frame too large");
      }
    } catch {
      if (signal.aborted) return;
    }
    if (!signal.aborted) {
      el("stream-status").textContent = "Stream disconnected. Reconnecting…";
      await new Promise((resolve) => setTimeout(resolve, 1000));
    }
  }
}

el("session-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  const code = el("code").value;
  el("code").value = "";
  const button = event.currentTarget.querySelector("button");
  button.disabled = true;
  clearSession("Starting session…");
  try {
    const data = await json(await serverFetch("/browser/session", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ code }),
    }));
    session = data.session;
    el("commands").disabled = false;
    el("session-status").textContent = "Session active until " + data.expires_at;
    stream = new AbortController();
    void connect(stream.signal, session);
  } catch (error) {
    clearSession(error.message);
  } finally {
    button.disabled = false;
  }
});

el("services").addEventListener("click", async () => {
  try {
    await manage("/services");
  } catch (error) {
    el("result").textContent = error.message;
  }
});

el("activate").addEventListener("click", async () => {
  const id = el("scenario").value;
  if (!/^[a-z][a-z0-9_-]{0,62}$/.test(id)) {
    el("result").textContent = "Enter a scenario ID.";
    return;
  }
  try {
    const status = await serverFetch("/status");
    if (status.status === 401) {
      clearSession("Session expired or revoked");
      return;
    }
    await json(status);
    await manage("/scenarios/" + id + "/activate", {
      method: "POST", headers: { "If-Match": status.headers.get("ETag") },
    });
  } catch (error) {
    el("result").textContent = error.message;
  }
});

el("logout").addEventListener("click", async () => {
  const credential = session;
  clearSession("Session ended");
  try {
    const response = await serverFetch("/browser/session", { method: "DELETE" }, credential);
    if (!response.ok && response.status !== 401) throw new Error();
  } catch {
    el("session-status").textContent = "Session cleared in this tab. Server revocation could not be confirmed.";
  }
});

window.addEventListener("pagehide", () => clearSession("No session"));
