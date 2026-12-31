import { describe, expect, it } from "vitest";
import { actionOf, escapeStep, type Press } from "./keys";

const press = (code: string, key: string, patch: Partial<Press> = {}): Press => ({
  code,
  key,
  shiftKey: false,
  altKey: false,
  ctrlKey: false,
  metaKey: false,
  ...patch
});

describe("keys", () => {
  it("chooses the signature with the S key of a Russian layout", () => {
    expect(actionOf(press("KeyS", "ы"), false)).toEqual({ kind: "arm", type: "signature" });
    expect(actionOf(press("KeyZ", "я", { ctrlKey: true }), false)).toEqual({ kind: "undo" });
  });

  it("undoes with the Z of a German layout, which is at the place of Y", () => {
    expect(actionOf(press("KeyY", "z", { ctrlKey: true }), false)).toEqual({ kind: "undo" });
    expect(actionOf(press("KeyZ", "y", { ctrlKey: true }), false)).toEqual({ kind: "redo" });
    expect(actionOf(press("KeyZ", "y"), false)).toBeNull();
  });

  it("leaves the keys of an input alone", () => {
    expect(actionOf(press("KeyS", "s"), true)).toBeNull();
    expect(actionOf(press("KeyZ", "z", { metaKey: true }), true)).toBeNull();
  });

  it("moves by 1 and 10 and resizes with Alt", () => {
    expect(actionOf(press("ArrowLeft", "ArrowLeft", { shiftKey: true }), false)).toEqual({
      kind: "move",
      dx: -10,
      dy: 0
    });
    expect(actionOf(press("ArrowDown", "ArrowDown", { altKey: true }), false)).toEqual({
      kind: "resize",
      dx: 0,
      dy: 1
    });
  });

  it("closes one thing at a time with Escape", () => {
    const open = { help: true, settings: true, armed: true, selection: true };
    const order = [];
    for (let step = escapeStep(open); step; step = escapeStep(open)) {
      order.push(step);
      open[step] = false;
    }
    expect(order).toEqual(["help", "settings", "armed", "selection"]);
  });
});
