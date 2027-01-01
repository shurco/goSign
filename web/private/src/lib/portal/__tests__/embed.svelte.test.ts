// The SDK of the sites of customers, static/embed.js. It is a plain script, so it is run as one.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import source from "../../../../static/embed.js?raw";

new Function(source)();
const { GoSign } = window as unknown as {
  GoSign: { open(options: object): { close(): void } };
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
  embed = GoSign.open({ url: URL_OF_SIGNER, container: document.body, onEvent });
});

afterEach(() => {
  embed.close();
  vi.useRealTimers();
});

describe("GoSign.open", () => {
  it("tells the page in the frame where its events go", () => {
    const address = new URL(frame().src);

    expect(address.pathname).toBe("/embed/token");
    expect(new URLSearchParams(address.hash.slice(1)).get("origin")).toBe(location.origin);
  });

  it("passes an event of its frame on", () => {
    post({ source: "gosign", type: "completed" });

    expect(onEvent).toHaveBeenCalledExactlyOnceWith({ type: "completed" });
  });

  it("ignores foreign origin", () => {
    post({ source: "gosign", type: "completed" }, { origin: "https://evil.example.com" });
    post({ source: "gosign", type: "completed" }, { from: window });
    post({ source: "other", type: "completed" });
    post({ source: "gosign", type: "unknown" });
    post(null);

    expect(onEvent).not.toHaveBeenCalled();
  });

  it("resize updates height", () => {
    post({ source: "gosign", type: "resize", height: 912 });

    expect(frame().style.height).toBe("912px");
  });

  it("close removes listener", () => {
    embed.close();

    // A removed frame has no window: a listener that is still there would take a message without a source
    post({ source: "gosign", type: "completed" }, { from: null });
    vi.runAllTimers();

    expect(document.querySelector("iframe")).toBeNull();
    expect(onEvent).not.toHaveBeenCalled();
  });

  it("reports a frame that says nothing, and no frame that has spoken", () => {
    vi.advanceTimersByTime(20000);

    expect(onEvent).toHaveBeenCalledExactlyOnceWith({ type: "error", code: "no_answer" });

    onEvent.mockClear();
    embed.close();
    embed = GoSign.open({ url: URL_OF_SIGNER, container: document.body, onEvent });
    post({ source: "gosign", type: "ready" });
    vi.advanceTimersByTime(20000);

    expect(onEvent).toHaveBeenCalledExactlyOnceWith({ type: "ready" });
  });

  it("refuses an address that is not of the web", () => {
    expect(() => GoSign.open({ url: "javascript:alert(1)", container: document.body })).toThrow("http or https");
  });
});
