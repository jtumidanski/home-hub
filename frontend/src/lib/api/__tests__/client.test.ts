import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { ApiRequestError, api } from "../client";

// We test ApiRequestError directly and the ApiClient via fetch mocking
const originalFetch = globalThis.fetch;

describe("ApiRequestError", () => {
  it("creates error with message and status", () => {
    const error = new ApiRequestError("Not Found", 404);
    expect(error.message).toBe("Not Found");
    expect(error.status).toBe(404);
    expect(error.name).toBe("ApiRequestError");
  });

  it("is an instance of Error", () => {
    const error = new ApiRequestError("Server Error", 500);
    expect(error).toBeInstanceOf(Error);
    expect(error).toBeInstanceOf(ApiRequestError);
  });
});

describe("ApiClient", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    globalThis.fetch = vi.fn();
  });

  afterEach(() => {
    globalThis.fetch = originalFetch;
  });

  async function getApi() {
    // Re-import to get fresh instance
    const mod = await import("../client");
    return mod.api;
  }

  it("sets tenant header on requests", async () => {
    const api = await getApi();
    api.setTenant({ id: "tenant-123" });

    (globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({ data: [] }),
    });

    await api.get("/test");

    const fetchCall = (globalThis.fetch as ReturnType<typeof vi.fn>).mock.calls[0]!;
    expect(fetchCall[1].headers["X-Tenant-ID"]).toBe("tenant-123");
  });

  it("clears tenant header after clearTenant", async () => {
    const api = await getApi();
    api.setTenant({ id: "tenant-123" });
    api.clearTenant();

    (globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({ data: [] }),
    });

    await api.get("/test");

    const fetchCall = (globalThis.fetch as ReturnType<typeof vi.fn>).mock.calls[0]!;
    expect(fetchCall[1].headers["X-Tenant-ID"]).toBeUndefined();
  });

  it("sets JSON:API accept header", async () => {
    const api = await getApi();

    (globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({ data: [] }),
    });

    await api.get("/test");

    const fetchCall = (globalThis.fetch as ReturnType<typeof vi.fn>).mock.calls[0]!;
    expect(fetchCall[1].headers.Accept).toBe("application/vnd.api+json");
  });

  it("throws ApiRequestError on non-ok response", async () => {
    const api = await getApi();

    (globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
      ok: false,
      status: 404,
      json: () => Promise.resolve({ errors: [{ detail: "Resource not found" }] }),
    });

    await expect(api.get("/missing")).rejects.toMatchObject({
      message: "Resource not found",
      status: 404,
      type: "not-found",
    });
    await expect(api.get("/missing", { skipDeduplication: true })).rejects.toMatchObject({
      message: "Resource not found",
      status: 404,
    });
  });

  it("throws ApiRequestError with status text when JSON parse fails", async () => {
    const api = await getApi();

    (globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
      ok: false,
      status: 502,
      json: () => Promise.reject(new Error("not json")),
    });

    await expect(api.get("/bad-gateway", { skipDeduplication: true, maxRetries: 0 })).rejects.toMatchObject({
      message: "Request failed with status 502",
      status: 502,
    });
  });

  it("sends POST with JSON:API content type", async () => {
    const api = await getApi();

    (globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
      ok: true,
      status: 200,
      headers: new Headers({ "content-length": "42" }),
      text: () => Promise.resolve(JSON.stringify({ data: { id: "1" } })),
    });

    await api.post("/tasks", { data: { type: "tasks", attributes: { title: "Test" } } });

    const fetchCall = (globalThis.fetch as ReturnType<typeof vi.fn>).mock.calls[0]!;
    expect(fetchCall[1].method).toBe("POST");
    expect(fetchCall[1].headers["Content-Type"]).toBe("application/vnd.api+json");
    expect(JSON.parse(fetchCall[1].body)).toEqual({
      data: { type: "tasks", attributes: { title: "Test" } },
    });
  });

  it("sends PATCH with JSON:API content type", async () => {
    const api = await getApi();

    (globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({ data: { id: "1" } }),
    });

    await api.patch("/tasks/1", { data: { type: "tasks", id: "1", attributes: { status: "completed" } } });

    const fetchCall = (globalThis.fetch as ReturnType<typeof vi.fn>).mock.calls[0]!;
    expect(fetchCall[1].method).toBe("PATCH");
  });

  it("sends DELETE without body", async () => {
    const api = await getApi();

    (globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
      ok: true,
    });

    await api.delete("/tasks/1");

    const fetchCall = (globalThis.fetch as ReturnType<typeof vi.fn>).mock.calls[0]!;
    expect(fetchCall[1].method).toBe("DELETE");
  });

  it("deduplicates concurrent GET requests", async () => {
    const api = await getApi();

    (globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({ data: [] }),
    });

    const [r1, r2] = await Promise.all([api.get("/tasks"), api.get("/tasks")]);

    expect(globalThis.fetch).toHaveBeenCalledTimes(1);
    expect(r1).toEqual(r2);
  });

  it("skips deduplication when requested", async () => {
    const api = await getApi();

    (globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({ data: [] }),
    });

    await Promise.all([
      api.get("/tasks", { skipDeduplication: true }),
      api.get("/tasks", { skipDeduplication: true }),
    ]);

    expect(globalThis.fetch).toHaveBeenCalledTimes(2);
  });

  it("retries on 5xx errors for GET requests", async () => {
    const api = await getApi();

    (globalThis.fetch as ReturnType<typeof vi.fn>)
      .mockResolvedValueOnce({ ok: false, status: 503 })
      .mockResolvedValueOnce({
        ok: true,
        json: () => Promise.resolve({ data: [] }),
      });

    const result = await api.get("/flaky", { skipDeduplication: true, retryDelay: 1, maxRetries: 1 });
    expect(result).toEqual({ data: [] });
    expect(globalThis.fetch).toHaveBeenCalledTimes(2);
  });

  it("does not retry POST requests", async () => {
    const api = await getApi();

    (globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
      ok: false,
      status: 500,
      json: () => Promise.resolve({ errors: [{ detail: "Server error" }] }),
    });

    await expect(api.post("/tasks", {})).rejects.toThrow("Server error");
    expect(globalThis.fetch).toHaveBeenCalledTimes(1);
  });

  it("upload defaults to POST and sends FormData without a content type", async () => {
    const api = await getApi();
    (globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
      ok: true,
      status: 200,
      json: () => Promise.resolve({ data: {} }),
    });
    const form = new FormData();
    await api.upload("/things", form);
    const [, init] = (globalThis.fetch as ReturnType<typeof vi.fn>).mock.calls[0]!;
    expect(init.method).toBe("POST");
    expect(init.body).toBe(form);
    expect(Object.keys(init.headers as Record<string, string>).map((k) => k.toLowerCase())).not.toContain("content-type");
  });

  it("upload honours method PUT", async () => {
    const api = await getApi();
    (globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
      ok: true,
      status: 200,
      json: () => Promise.resolve({ data: {} }),
    });
    await api.upload("/recipes/r1/image", new FormData(), { method: "PUT" });
    const [url, init] = (globalThis.fetch as ReturnType<typeof vi.fn>).mock.calls[0]!;
    expect(url).toBe("/api/v1/recipes/r1/image");
    expect(init.method).toBe("PUT");
  });
});

describe("ApiClient household access", () => {
  const fetchMock = () => globalThis.fetch as ReturnType<typeof vi.fn>;
  let unsubscribe: (() => void) | undefined;

  const ok = () => new Response(JSON.stringify({ data: [] }), { status: 200 });
  const failure = (status: number, code?: string) =>
    new Response(JSON.stringify({ errors: [{ detail: "nope", ...(code ? { code } : {}) }] }), { status });
  const forbidden = () => failure(403, "context_forbidden");
  const flush = () => new Promise((resolve) => setTimeout(resolve, 0));

  beforeEach(() => {
    globalThis.fetch = vi.fn();
    api.clearTenant();
    api.clearCache();
    api.clearPendingRequests();
    api.setTenant({ id: "t-1" });
    api.setHousehold({ id: "h-1" });
  });

  afterEach(() => {
    unsubscribe?.();
    unsubscribe = undefined;
    globalThis.fetch = originalFetch;
  });

  function subscribe(handler: () => Promise<void> = () => Promise.resolve()) {
    const spy = vi.fn(handler);
    unsubscribe = api.onContextForbidden(spy);
    return spy;
  }

  it.each([
    ["get", () => api.get("/x")],
    ["getText", () => api.getText("/x")],
    ["post", () => api.post("/x", { a: 1 })],
  ])("dedupes %s per household", async (_name, call) => {
    fetchMock().mockImplementation(() => Promise.resolve(ok()));
    const first = call();
    api.setHousehold({ id: "h-2" });
    const second = call();
    await Promise.all([first, second]);
    expect(fetchMock()).toHaveBeenCalledTimes(2);
  });

  it("caches get per household", async () => {
    fetchMock().mockImplementation(() => Promise.resolve(ok()));
    const options = { cache: { ttl: 60_000 } };
    await api.get("/x", options);
    api.setHousehold({ id: "h-2" });
    await api.get("/x", options);
    expect(fetchMock()).toHaveBeenCalledTimes(2);
  });

  function deferredResponse() {
    let resolve!: (response: Response) => void;
    const promise = new Promise<Response>((r) => { resolve = r; });
    return { promise, resolve };
  }
  const owned = (owner: string) => new Response(JSON.stringify({ owner }), { status: 200 });

  it("does not cache a get that was in flight when the cache was cleared", async () => {
    const late = deferredResponse();
    fetchMock()
      .mockReturnValueOnce(late.promise)
      .mockImplementation(() => Promise.resolve(owned("fresh")));
    const options = { cache: { ttl: 60_000 } };

    const first = api.get("/x", options);
    api.clearCache();
    late.resolve(owned("late"));
    await expect(first).resolves.toEqual({ owner: "late" });

    await expect(api.get("/x", options)).resolves.toEqual({ owner: "fresh" });
    await expect(api.get("/x", options)).resolves.toEqual({ owner: "fresh" });
    expect(fetchMock()).toHaveBeenCalledTimes(2);
  });

  it("does not cache a revalidation that was in flight when the cache was cleared", async () => {
    const late = deferredResponse();
    fetchMock()
      .mockResolvedValueOnce(owned("old"))
      .mockReturnValueOnce(late.promise)
      .mockImplementation(() => Promise.resolve(owned("fresh")));
    const options = { cache: { ttl: 60_000 } };

    await api.get("/x", { cache: { ttl: -1, staleWhileRevalidate: true } });
    await expect(api.get("/x", options)).resolves.toEqual({ owner: "old" });
    api.clearCache();
    late.resolve(owned("late"));
    await flush();

    await expect(api.get("/x", options)).resolves.toEqual({ owner: "fresh" });
    expect(fetchMock()).toHaveBeenCalledTimes(3);
  });

  it("drops the household header after clearHousehold", async () => {
    fetchMock().mockImplementation(() => Promise.resolve(ok()));
    api.clearHousehold();
    await api.get("/x");
    const headers = fetchMock().mock.calls[0]![1].headers;
    expect(headers["X-Tenant-ID"]).toBe("t-1");
    expect(headers["X-Household-ID"]).toBeUndefined();
  });

  it("calls the handler once for concurrent denials and again later", async () => {
    let release!: () => void;
    const handler = subscribe(() => new Promise<void>((resolve) => { release = resolve; }));
    fetchMock().mockImplementation(() => Promise.resolve(forbidden()));

    const results = await Promise.allSettled(
      Array.from({ length: 10 }, (_, i) => api.get(`/x/${i}`)),
    );
    expect(results.every((r) => r.status === "rejected")).toBe(true);
    expect(handler).toHaveBeenCalledTimes(1);

    release();
    await flush();
    await expect(api.get("/again")).rejects.toMatchObject({ status: 403, code: "context_forbidden", message: "nope" });
    expect(handler).toHaveBeenCalledTimes(2);
    release();
  });

  it.each([
    ["get", () => api.get("/x")],
    ["getText", () => api.getText("/x")],
    ["post", () => api.post("/x", {})],
    ["put", () => api.put("/x", {})],
    ["patch", () => api.patch("/x", {})],
    ["delete", () => api.delete("/x")],
    ["upload", () => api.upload("/x", new FormData())],
    ["download", () => api.download("/x")],
  ])("calls the handler on a denied %s", async (_name, call) => {
    const handler = subscribe();
    fetchMock().mockImplementation(() => Promise.resolve(forbidden()));
    await expect(call()).rejects.toMatchObject({ code: "context_forbidden" });
    await flush();
    expect(handler).toHaveBeenCalledTimes(1);
  });

  it("calls the handler on a denied background revalidation", async () => {
    const handler = subscribe();
    const options = { cache: { ttl: -1, staleWhileRevalidate: true } };
    fetchMock().mockResolvedValueOnce(ok()).mockResolvedValueOnce(forbidden());
    await api.get("/x", options);
    await api.get("/x", options);
    await flush();
    await flush();
    expect(handler).toHaveBeenCalledTimes(1);
  });

  it("calls the handler on a denied upload with progress", async () => {
    const handler = subscribe();
    class FakeXhr {
      status = 403;
      statusText = "Forbidden";
      responseText = JSON.stringify({ errors: [{ detail: "denied", code: "context_forbidden" }] });
      withCredentials = false;
      upload = { addEventListener: () => {} };
      private listeners: Record<string, () => void> = {};
      open() {}
      setRequestHeader() {}
      addEventListener(name: string, fn: () => void) { this.listeners[name] = fn; }
      send() { this.listeners["load"]!(); }
    }
    vi.stubGlobal("XMLHttpRequest", FakeXhr);
    try {
      await expect(api.upload("/x", new FormData(), { onProgress: () => {} })).rejects.toMatchObject({
        message: "denied",
        status: 403,
        code: "context_forbidden",
      });
      await flush();
      expect(handler).toHaveBeenCalledTimes(1);
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it("does not call the handler for a 403 without the code", async () => {
    const handler = subscribe();
    fetchMock().mockImplementation(() => Promise.resolve(failure(403)));
    await expect(api.get("/x")).rejects.toMatchObject({ status: 403 });
    await flush();
    expect(handler).not.toHaveBeenCalled();
  });

  it.each(["/contexts/current", "/contexts/current?include=tenant"])(
    "does not call the handler for %s",
    async (path) => {
      const handler = subscribe();
      fetchMock().mockImplementation(() => Promise.resolve(forbidden()));
      await expect(api.get(path)).rejects.toMatchObject({ code: "context_forbidden" });
      await flush();
      expect(handler).not.toHaveBeenCalled();
    },
  );

  it.each([
    ["rejects", () => Promise.reject(new Error("boom"))],
    ["throws", (): Promise<void> => { throw new Error("boom"); }],
  ])("swallows a handler that %s and calls it again", async (_name, impl) => {
    const handler = subscribe(impl);
    fetchMock().mockImplementation(() => Promise.resolve(forbidden()));
    await expect(api.get("/x")).rejects.toMatchObject({ code: "context_forbidden" });
    await flush();
    await expect(api.get("/x")).rejects.toMatchObject({ code: "context_forbidden" });
    await flush();
    expect(handler).toHaveBeenCalledTimes(2);
  });

  it("unsubscribe removes only its own handler", async () => {
    const first = vi.fn(() => Promise.resolve());
    const removeFirst = api.onContextForbidden(first);
    const second = subscribe();
    removeFirst();
    fetchMock().mockImplementation(() => Promise.resolve(forbidden()));
    await expect(api.get("/x")).rejects.toBeDefined();
    await flush();
    expect(first).not.toHaveBeenCalled();
    expect(second).toHaveBeenCalledTimes(1);
  });

  it("does not retry membership_unavailable", async () => {
    fetchMock().mockImplementation(() => Promise.resolve(failure(503, "membership_unavailable")));
    await expect(api.get("/x", { retryDelay: 1 })).rejects.toMatchObject({
      status: 503,
      code: "membership_unavailable",
      message: "nope",
    });
    expect(fetchMock()).toHaveBeenCalledTimes(1);
  });

  it.each([
    ["503 without a code", () => failure(503)],
    ["503 with a non-JSON body", () => new Response("<html>", { status: 503 })],
    ["500", () => failure(500, "membership_unavailable")],
  ])("still retries a %s", async (_name, response) => {
    fetchMock().mockImplementation(() => Promise.resolve(response()));
    await expect(api.get("/x", { retryDelay: 1 })).rejects.toMatchObject({ type: "server" });
    expect(fetchMock()).toHaveBeenCalledTimes(4);
  });

  it("has no code for a non-JSON error body", async () => {
    fetchMock().mockImplementation(() => Promise.resolve(new Response("<html>", { status: 404 })));
    const error = await api.get("/x").catch((e: unknown) => e);
    expect(error).not.toHaveProperty("code");
  });
});
