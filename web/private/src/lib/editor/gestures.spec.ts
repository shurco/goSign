import { describe, expect, it } from "vitest";
import { grabbed, moved, resized, standing } from "./gestures";
import { field, form, place } from "./testing";

const size = { width: 1000, height: 1000 };

describe("moving", () => {
  it("stops a group at the edge of the page as one", () => {
    const state = form([
      field("a", "text", { places: [place({ x: 0.6 })] }),
      field("b", "text", { places: [place({ x: 0.75, y: 0.3 })] })
    ]);
    const grabs = grabbed(state, ["a", "b"], { fieldId: "a", index: 0 });
    const { changes } = moved(grabs, { x: 0.5, y: 0 }, { pageId: "p1", others: [], size: null });
    expect(changes.map((change) => change.place.x)).toEqual([0.65, 0.8]);
  });

  it("does not snap without a size, as with Alt", () => {
    const state = form([field("a"), field("b", "text", { places: [place({ x: 0.5, y: 0.5 })] })]);
    const grabs = grabbed(state, ["a"], { fieldId: "a", index: 0 });
    const others = standing(state, "p1", grabs);
    const delta = { x: 0.404, y: 0 };
    expect(moved(grabs, delta, { pageId: "p1", others, size }).changes[0].place.x).toBe(0.5);
    expect(moved(grabs, delta, { pageId: "p1", others, size: null }).changes[0].place.x).toBe(0.504);
  });

  it("keeps a resized place on the page", () => {
    const [change] = resized({ fieldId: "a", index: 0, origin: place() }, { x: 5, y: 5 }).changes;
    expect(change.place).toMatchObject({ x: 0.1, y: 0.1, w: 0.9, h: 0.9 });
  });
});
