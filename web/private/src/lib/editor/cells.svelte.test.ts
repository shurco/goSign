import { describe, expect, it } from "vitest";
import { cellsAt } from "./gestures";
import { createValueEdit } from "./inline";
import { createPlacing } from "./placing";
import { startPress } from "./pointer";
import { Screen } from "./screen.svelte";
import { createEditor } from "./state.svelte";
import { field, form, place } from "./testing";

const own = place({ x: 0.2, w: 0.4 });

describe("the number of cells from the pointer", () => {
  it.each([
    [0.2 + 0.4 / 8, 8],
    [0.9, 1],
    [0.2 + 1e-4, 40],
    [0.2, null],
    [0.1, null]
  ])("at %s is %s", (x, cells) => {
    expect(cellsAt(own, x)).toBe(cells);
  });
});

function setup() {
  const two = [place({ x: 0.2, w: 0.4, cells: 10 }), place({ page_id: "p2", cells: 10 })];
  const editor = createEditor(form([field("a", "cells", { places: two })]));
  editor.select(["a"]);
  const screen = new Screen();
  const context = {
    editor,
    screen,
    placing: createPlacing(editor, screen),
    values: createValueEdit(editor, screen),
    ratio: () => Math.SQRT2
  };
  const page = document.createElement("section");
  page.dataset.page = "p1";
  page.getBoundingClientRect = () => new DOMRect(0, 0, 1000, 1414);
  page.innerHTML = '<div data-field="a" data-place="0"><span data-cells></span></div>';
  const at = (clientX: number) =>
    ({
      target: page.querySelector("[data-cells]"),
      pointerType: "mouse",
      clientX,
      clientY: 100,
      shiftKey: false
    }) as unknown as PointerEvent;
  return { editor, screen, press: startPress(context, at(240))!, at };
}

const cellsOf = (editor: ReturnType<typeof setup>["editor"]) => editor.form.fields[0].places.map((item) => item.cells);

describe("a drag of the line of the first cell", () => {
  it("gives all places the same number, in one step of undo", () => {
    const { editor, screen, press, at } = setup();
    press.move(at(250));
    expect(screen.preview?.changes.map((change) => change.place.cells)).toEqual([8, 8]);
    expect(editor.form.fields[0].places[0].w).toBe(0.4);
    press.end(at(250));
    expect(cellsOf(editor)).toEqual([8, 8]);
    editor.undo();
    expect(cellsOf(editor)).toEqual([10, 10]);
    expect(editor.canUndo).toBe(false);
  });

  it("changes nothing when it is interrupted", () => {
    const { editor, press, at } = setup();
    press.move(at(250));
    expect(cellsOf(editor)).toEqual([10, 10]);
    expect(editor.canUndo).toBe(false);
  });
});
