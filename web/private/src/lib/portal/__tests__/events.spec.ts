import { describe, expect, it, vi } from "vitest";
import { parentTeller } from "../events";

function framed(hash: string) {
  const parent = { postMessage: vi.fn() };
  return { view: { location: { hash }, parent } as unknown as Window, parent };
}

const hashOf = (origin: string) => `#${new URLSearchParams({ origin })}`;

describe("parentTeller", () => {
  it("sends to the origin that the SDK has passed, and only there", () => {
    const { view, parent } = framed(hashOf("https://app.example.com"));

    parentTeller(view)({ type: "signed" });

    expect(parent.postMessage).toHaveBeenCalledExactlyOnceWith(
      { source: "firmisto", type: "signed" },
      "https://app.example.com"
    );
  });

  it("keeps the origin when the fragment is gone", () => {
    const { view, parent } = framed(hashOf("http://localhost:5173"));
    const tell = parentTeller(view);
    view.location.hash = "";

    tell({ type: "completed" });

    expect(parent.postMessage).toHaveBeenCalledWith(expect.anything(), "http://localhost:5173");
  });

  it.each(["", "#", hashOf("*"), hashOf("/"), hashOf("null"), hashOf("https://app.example.com/path")])(
    "sends nothing with the fragment %j",
    (hash) => {
      const { view, parent } = framed(hash);

      parentTeller(view)({ type: "ready" });

      expect(parent.postMessage).not.toHaveBeenCalled();
    }
  );

  it("sends nothing when no page is around", () => {
    const view = { location: { hash: hashOf("https://app.example.com") }, postMessage: vi.fn() } as any;
    view.parent = view;

    parentTeller(view)({ type: "ready" });

    expect(view.postMessage).not.toHaveBeenCalled();
  });
});
