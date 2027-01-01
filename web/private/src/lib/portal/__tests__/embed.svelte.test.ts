// The SDK of the sites of customers, static/embed.js. It is a plain script, so it is run as one.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import source from "../../../../static/embed.js?raw";

new Function(source)();
const { Firmisto } = window as unknown as {
  Firmisto: { open(options: object): { close(): void } };
};

const URL_OF_SIGNER = "https://sign.example.com/embed/token";
const ORIGIN = "https://sign.example.com";

const onEvent = vi.fn();
let embed: { close(): void };

const frame = () => document.querySelector("iframe")!;

function post(data: unknown, { origin = ORIGIN, from = frame().contentWindow } = {}): void {
  window.dispatchEvent(new MessageEvent("message", { data, origin, source: from }));
}

beforeEach(() => {
  vi.useFakeTimers();
  onEvent.mockClear();
  embed = Firmisto.open({ url: URL_OF_SIGNER, container: document.body, onEvent });
});

afterEach(() => {
  embed.close();
  vi.useRealTimers();
});

describe("Firmisto.open", () => {
  it("tells the page in the frame where its events go", () => {
    const address = new URL(frame().src);

    expect(address.pathname).toBe("/embed/token");
    expect(new URLSearchParams(address.hash.slice(1)).get("origin")).toBe(location.origin);
  });

  it("passes an event of its frame on", () => {
    post({ source: "firmisto", type: "completed" });

    expect(onEvent).toHaveBeenCalledExactlyOnceWith({ type: "completed" });
  });

  it("ignores foreign origin", () => {
    post({ source: "firmisto", type: "completed" }, { origin: "https://evil.example.com" });
    post({ source: "firmisto", type: "completed" }, { from: window });
    post({ source: "other", type: "completed" });
    post({ source: "firmisto", type: "unknown" });
    post(null);

    expect(onEvent).not.toHaveBeenCalled();
  });

  it("resize updates height", () => {
    post({ source: "firmisto", type: "resize", height: 912 });

    expect(frame().style.height).toBe("912px");
  });

  it("close removes listener", () => {
    embed.close();

    // A removed frame has no window: a listener that is still there would take a message without a source
    post({ source: "firmisto", type: "completed" }, { from: null });
    vi.runAllTimers();

    expect(document.querySelector("iframe")).toBeNull();
    expect(onEvent).not.toHaveBeenCalled();
  });

  it("reports a frame that says nothing, and no frame that has spoken", () => {
    vi.advanceTimersByTime(20000);

    expect(onEvent).toHaveBeenCalledExactlyOnceWith({ type: "error", code: "no_answer" });

    onEvent.mockClear();
    embed.close();
    embed = Firmisto.open({ url: URL_OF_SIGNER, container: document.body, onEvent });
    post({ source: "firmisto", type: "ready" });
    vi.advanceTimersByTime(20000);

    expect(onEvent).toHaveBeenCalledExactlyOnceWith({ type: "ready" });
  });

  it("refuses an address that is not of the web", () => {
    expect(() => Firmisto.open({ url: "javascript:alert(1)", container: document.body })).toThrow("http or https");
  });
});
