export type Session = { owner: string; read_only: boolean };
type Page<T> = { items: T[]; next_after?: string };
export class RequestError extends Error {
  constructor(
    publicCode: string,
    readonly details?: unknown,
    readonly status?: number,
  ) {
    super(publicCode);
  }
}
export class Catalog {
  private readonly base: string;

  private readonly aborted = new AbortController();
  private readonly expired: () => void;
  private readonly retries = new Map<string, string>();
  constructor(expired: () => void) {
    this.expired = expired;
    this.base = "/api";
  }
  close() {
    this.aborted.abort();
  }
  async session(
    method = "GET",
    credentials?: { token: string } | { username: string; password: string },
  ): Promise<Session> {
    return this.request("/session", method, credentials);
  }
  async app<T>(path: string, method = "GET", payload?: object, signal?: AbortSignal): Promise<T> {
    return this.request(`/app${path}`, method, payload, signal);
  }
  private async request(path: string, method: string, payload?: unknown, cancel?: AbortSignal) {
    const signal = cancel ? AbortSignal.any([this.aborted.signal, cancel]) : this.aborted.signal;
    const response = await fetch(this.base + path, {
      method,
      credentials: "same-origin",
      headers: {
        Accept: "application/json",
        ...(payload ? { "Content-Type": "application/json" } : {}),
      },
      signal,
      cache: "no-store",
      redirect: "error",
      body: payload ? JSON.stringify(payload) : undefined,
    });
    signal.throwIfAborted();
    if (response.status === 401 || (path === "/session" && method !== "GET")) this.retries.clear();
    if (response.status === 204) return;
    if (response.status === 401) this.expired();
    const item = await response.json().catch(() => ({ code: "bad_response" }));
    signal.throwIfAborted();
    if (!response.ok || item?.code)
      throw new RequestError(item?.code || item?.error || "request_failed", item?.details, response.status);
    return item;
  }
  async call<T>(name: string, input: object = {}, write = false): Promise<T> {
    // Keep a retry key only for an indeterminate write, never for a new user decision.
    let signature = write ? JSON.stringify([name, input]) : "";
    if (write && name === "upload_asset_image") {
      // Preserve only a short digest while a large upload is awaiting a definitive receipt.
      const bytes = new TextEncoder().encode(signature);
      const digest = await crypto.subtle.digest("SHA-256", bytes);
      signature = Array.from(new Uint8Array(digest), (v) => v.toString(16).padStart(2, "0")).join("");
    }
    const key = write ? (this.retries.get(signature) ?? crypto.randomUUID()) : undefined;
    if (key) this.retries.set(signature, key);
    try {
      const row = await this.request("/catalog", "POST", {
        name,
        input,
        request_key: key,
      });
      if (!row || !("data" in row)) throw new RequestError("bad_response");
      this.retries.delete(signature);
      return row.data;
    } catch (e) {
      if (
        e instanceof RequestError &&
        !["internal_error", "bad_response", "workflow_unavailable"].includes(e.message)
      )
        this.retries.delete(signature);
      throw e;
    }
  }
  async list<T>(name: string, extra: object = {}): Promise<T[]> {
    const all: T[] = [];
    let after: string | undefined;
    do {
      const page: Page<T> = await this.call(name, {
        ...extra,
        limit: 50,
        after,
      });
      all.push(...page.items);
      if (page.next_after && after === page.next_after) throw new RequestError("bad_response");
      after = page.next_after;
    } while (after);
    return all;
  }
}
