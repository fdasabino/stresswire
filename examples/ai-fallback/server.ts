import http from "node:http";
import type { IncomingMessage, Server, ServerResponse } from "node:http";
import { once } from "node:events";
import type { AddressInfo } from "node:net";

const [proxyURL, appPort, providerPort] = process.argv.slice(2);
const providerRoute = new URL(proxyURL);
if (providerRoute.origin !== `http://127.0.0.1:${providerRoute.port}` ||
    providerRoute.username || providerRoute.password || providerRoute.search || providerRoute.hash) {
  throw new Error("Expected a fixed numeric loopback proxy URL");
}
const contextHeader = "x-stresswire-test-context";

function answer(request: IncomingMessage, response: ServerResponse) {
  if (request.method !== "GET" || request.url !== "/answer") {
    response.writeHead(404).end();
    return;
  }
  const credentials = request.headersDistinct[contextHeader];
  // The token lives in this invocation and is used only for the configured route.
  const headers = credentials?.length === 1 ? { [contextHeader]: credentials[0] } : {};
  const requestLifetime = new AbortController();
  const remote = http.get(providerRoute, {
    headers, signal: AbortSignal.any([requestLifetime.signal, AbortSignal.timeout(200)]),
  }, reply => {
    reply.resume();
    finish(reply.statusCode === 200);
  });
  remote.once("error", () => finish(false));
  response.once("close", () => requestLifetime.abort());

  function finish(live: boolean) {
    if (response.destroyed || response.writableEnded) return;
    response.setHeader("Content-Type", "application/json");
    response.end(JSON.stringify(live ? { mode: "live", answer: "synthetic reply" } :
      { mode: "fallback", answer: "provider temporarily unavailable" }));
  }
}

const provider = http.createServer((request, response) => {
  const valid = request.method === "GET" && request.url === "/generate" && !(contextHeader in request.headers);
  response.writeHead(valid ? 200 : 400).end();
});
const application = http.createServer(answer);
async function listen(server: Server, port: string) {
  if (!/^\d+$/.test(port)) throw new Error("Expected a numeric fixture port");
  server.listen(Number(port), "127.0.0.1");
  await once(server, "listening");
  return (server.address() as AddressInfo).port;
}
const dependency = await listen(provider, providerPort);
const app = await listen(application, appPort);
console.log(`application=127.0.0.1:${app} dependency=127.0.0.1:${dependency}`);
for (const signal of ["SIGINT", "SIGTERM"] as const) {
  process.once(signal, () => {
    application.close();
    provider.close();
  });
}
