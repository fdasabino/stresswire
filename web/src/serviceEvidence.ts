import type { Entry, RequestEntry, Service } from "./api";

export type Observation = {
  latest?: RequestEntry;
  success?: RequestEntry;
  previous?: RequestEntry;
};

// A request can finish after an edit. Use its captured revision, not the
// order of completion, and only cross known, unrelated catalog changes.
export function observations(entries: Entry[], revision: number) {
  const byService = new Map<string, Observation>();
  const changedAt = new Map<string, number>();
  let floor = revision;
  for (let i = entries.length - 1; i >= 0; i--) {
    const entry = entries[i];
    if (entry.kind !== "configuration_changed") continue;
    const { action, resource, revision: changed } = entry.change;
    if (changed > floor) continue;
    if (changed !== floor || action === "imported") break;
    if (action.startsWith("service_")) {
      if (!resource) break;
      if (!changedAt.has(resource)) changedAt.set(resource, changed);
    } else if (!action.startsWith("scenario_")) break;
    floor--;
  }
  for (const entry of entries) {
    if (entry.kind !== "request_completed") continue;
    const r = entry.request;
    if (!r.service) continue;
    const result = byService.get(r.service) ?? {};
    byService.set(r.service, result);
    if (
      r.revision < (changedAt.get(r.service) ?? floor) ||
      r.revision > revision
    ) {
      result.previous = entry;
      continue;
    }
    result.latest = entry;
    if (
      r.outcome === "forwarded" &&
      r.forwarded &&
      !r.fault &&
      !r.upstream_error &&
      r.status >= 200 &&
      r.status < 300
    )
      result.success = entry;
  }
  return byService;
}

export function proxyBase(listen: string) {
  const address = new URL("http://" + listen);
  if (address.hostname === "0.0.0.0") address.hostname = "127.0.0.1";
  if (address.hostname === "[::]") address.hostname = "[::1]";
  return address.origin;
}

export function proxyURL(listen: string, route: string) {
  if (
    !/^\/[A-Za-z0-9._~/-]*$/.test(route) ||
    (route !== "/" &&
      route
        .split("/")
        .slice(1)
        .some((part) => !part || part === "." || part === ".."))
  )
    return;
  return proxyBase(listen) + route;
}

export function sampleCommand(url: string, upstream: Service["upstream"]) {
  // Only suggest a manual GET at the route itself. Appending a sample
  // suffix could select a different, more specific service.
  const local = /^https?:\/\/(?:127(?:\.\d{1,3}){3}|\[::1\])(?::\d+)?(?:\/|$)/i;
  if (local.test(url) && local.test(upstream)) {
    return (
      "curl -q --noproxy '*' -sS -o /dev/null -w 'HTTP %{http_code}\\n' '" +
      url +
      "'"
    );
  }
}
