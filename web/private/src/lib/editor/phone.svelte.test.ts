import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { createValueEdit } from "./inline";
import { createPlacing } from "./placing";
import { startPress } from "./pointer";
import { Screen } from "./screen.svelte";
import { createEditor } from "./state.svelte";
import { field, form, place } from "./testing";

// jsdom has no layout: nothing is under a point
beforeEach(() => void (document.elementsFromPoint = () => []));
afterEach(() => void Reflect.deleteProperty(document, "elementsFromPoint"));

function setup() {
  const editor = createEditor(form([field("a"), field("box", "checkbox", { places: [place({ y: 0.5 })] })]));
  const screen = new Screen();
  screen.narrow = true;
  const context = {
    editor,
    screen,
    placing: createPlacing(editor, screen),
    values: createValueEdit(editor, screen),
    ratio: () => Math.SQRT2
  };
  const page = document.createElement("section");
  page.dataset.page = "p1";
  page.getBoundingClientRect = () => new DOMRect(0, 0, 400, 565);
  page.innerHTML = '<div data-field="a" data-place="0"><span data-resize></span></div>';

  /** A finger goes from one point to another */
  function swipe(target: Element, dx: number): void {
    const down = { target, pointerType: "touch", clientX: 100, clientY: 100, shiftKey: false, altKey: true };
    const up = { ...down, clientX: 100 + dx } as unknown as PointerEvent;
    const press = startPress(context, down as unknown as PointerEvent)!;
    press.move(up);
    press.end(up);
  }
  const box = () => page.querySelector("[data-field]")!;
  const handle = () => page.querySelector("[data-resize]")!;
  const own = () => editor.form.fields[0].places[0];
  return { editor, screen, page, swipe, box, handle, own };
}

describe("a finger on a phone", () => {
  it("does not move a field that is not selected", () => {
    const { editor, swipe, box } = setup();
    swipe(box(), 80);
    expect(editor.canUndo).toBe(false);
    expect(editor.selection).toEqual([]);
  });

  it("selects with a tap and opens the settings", () => {
    const { editor, screen, swipe, box } = setup();
    swipe(box(), 0);
    expect(editor.selection).toEqual(["a"]);
    expect(screen.settings).toBe("a");
  });

  it("moves and resizes the selected field without opening the settings", () => {
    const { editor, screen, swipe, box, handle, own } = setup();
    editor.select(["a"]);
    swipe(box(), 40);
    expect(own().x).toBeCloseTo(0.2);
    swipe(handle(), 40);
    expect(own().w).toBeCloseTo(0.3);
    expect(screen.settings).toBeNull();
    editor.undo();
    editor.undo();
    expect(own().x).toBe(0.1);
  });

  it("makes nothing on an empty part of a page", () => {
    const { editor, page, swipe } = setup();
    swipe(page, 0);
    expect(editor.form.fields).toHaveLength(2);
  });
});
