import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { fetchWithAuth, setAuthNavigate } from "../auth";

// Another tab has used the shared refresh token first: the server refuses it here.
describe("refresh refused with 401", () => {
  const navigate = vi.fn();
  let store: Map<string, string>;

  const storeNewPair = () => {
    store.set("access_token", "new access");
    store.set("refresh_token", "new refresh");
  };

  beforeEach(() => {
    vi.useFakeTimers();
    setAuthNavigate(navigate);
    store = new Map([
      ["access_token", "expired access"],
      ["refresh_token", "used refresh"]
    ]);
    vi.stubGlobal("localStorage", {
      getItem: (key: string) => store.get(key) ?? null,
      setItem: (key: string, value: string) => store.set(key, value),
      removeItem: (key: string) => store.delete(key)
    });
    vi.stubGlobal("fetch", async (url: string, options: RequestInit) => {
      const isValid =
        url !== "/v1/auth/refresh" && new Headers(options.headers).get("Authorization") === "Bearer new access";
      return new Response("{}", { status: isValid ? 200 : 401 });
    });
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
    navigate.mockReset();
  });

  /** Starts a request and returns a function that reads its status, null while it is pending. */
  function request(): () => number | null {
    let status: number | null = null;
    void fetchWithAuth("/v1/templates").then((response) => (status = response.status));
    return () => status;
  }

  it("uses the pair another tab has already stored", async () => {
    const refused = globalThis.fetch;
    vi.stubGlobal("fetch", (url: string, options: RequestInit) => {
      if (url === "/v1/auth/refresh") {
        storeNewPair();
      }
      return refused(url, options);
    });

    const status = request();
    await vi.advanceTimersByTimeAsync(0);

    expect(status()).toBe(200);
    expect(navigate).not.toHaveBeenCalled();
  });

  it("waits for a pair another tab stores 200 ms later", async () => {
    setTimeout(storeNewPair, 200);

    const status = request();
    await vi.advanceTimersByTimeAsync(150);
    expect(status()).toBeNull();
    await vi.advanceTimersByTimeAsync(150);

    expect(status()).toBe(200);
    expect(store.get("refresh_token")).toBe("new refresh");
    expect(navigate).not.toHaveBeenCalled();
  });

  it("signs out after a second when nobody stores a new pair", async () => {
    const status = request();
    await vi.advanceTimersByTimeAsync(900);
    expect(navigate).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(200);

    expect(status()).toBe(401);
    expect(store.size).toBe(0);
    expect(navigate).toHaveBeenCalledExactlyOnceWith("/auth/signin");
  });

  it("signs out at once when another tab signs out", async () => {
    setTimeout(() => store.clear(), 200);

    const status = request();
    await vi.advanceTimersByTimeAsync(150);
    expect(navigate).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(150);

    expect(status()).toBe(401);
    expect(navigate).toHaveBeenCalledExactlyOnceWith("/auth/signin");
  });
});
