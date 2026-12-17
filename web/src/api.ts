import type { components, operations } from "./api-schema";

type Schema = components["schemas"];
type Read<K extends keyof operations> = operations[K] extends {
  responses: { 200: { content: { "application/json": { data: infer T } } } };
}
  ? T
  : never;

export type Service = Schema["Service"];
export type Scenario = Schema["Scenario"];
export type Rule = Schema["Rule"];
export type Fault = Schema["Fault"];
export type Config = Schema["Config"];
export type Metrics = Schema["Metrics"];
export type Revision = Schema["RevisionEntry"];
export type Entry = Schema["Event"];
export type RequestEntry = Extract<Entry, { kind: "request_completed" }>;
export type Status = Read<"getStatus">;
export type Version = Read<"getVersion">;
export type RevisionPage = Read<"listRevisions">;
export type EventPage = Schema["EventPage"];
export type Session = Schema["BrowserSession"];
export type Ready = Schema["StreamReady"];
export type Reset = Schema["StreamReset"];
export type Gap = Schema["StreamGap"];

export class APIError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
  ) {
    super(message);
  }
}

export function message(error: unknown) {
  if (error instanceof APIError) return error.message;
  return "Could not reach Stresswire. Check the local process and try again.";
}

export class Client {
  constructor(
    private readonly session?: string,
    private readonly expired?: () => void,
    private readonly lifetime?: AbortSignal,
  ) {}

  async fetch(path: string, init: RequestInit = {}) {
    const headers = new Headers(init.headers);
    headers.set("X-Stresswire-Browser", "1");
    if (this.session)
      headers.set("Authorization", "StresswireSession " + this.session);
    const signal =
      init.signal && this.lifetime
        ? AbortSignal.any([init.signal, this.lifetime])
        : (init.signal ?? this.lifetime);
    const response = await fetch("/api/v1" + path, {
      ...init,
      headers,
      signal,
      mode: "same-origin",
      credentials: "omit",
      redirect: "error",
      cache: "no-store",
      // Some engines serialize Origin as null on same-origin writes under
      // no-referrer. Send only the loopback origin so the exact check still works.
      referrerPolicy: "origin",
    });
    if (!response.ok) {
      if (response.status === 401 && this.session) this.expired?.();
      const body: Schema["Error"] | undefined = await response
        .json()
        .catch(() => undefined);
      throw new APIError(
        response.status,
        body?.error?.code ?? "request_failed",
        body?.error?.message ?? "The management request failed.",
      );
    }
    return response;
  }

  async data<T>(
    path: string,
    init?: RequestInit,
  ): Promise<{ data: T; etag: string | null }> {
    const response = await this.fetch(path, init);
    const body: { data: T } = await response.json();
    return { data: body.data, etag: response.headers.get("ETag") };
  }

  json<T>(path: string, method: string, value: unknown, etag?: string) {
    const headers = new Headers({ "Content-Type": "application/json" });
    if (etag) headers.set("If-Match", etag);
    return this.data<T>(path, { method, headers, body: JSON.stringify(value) });
  }

  mutate(path: string, method: string, etag: string) {
    return this.data<Schema["Revision"]>(path, {
      method,
      headers: { "If-Match": etag },
    });
  }
}
