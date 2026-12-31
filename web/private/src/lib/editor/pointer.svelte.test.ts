import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { createValueEdit } from "./inline";
import { createPlacing } from "./placing";
import { startPress } from "./pointer";
import { Screen } from "./screen.svelte";
import { createEditor } from "./state.svelte";
import { field, form } from "./testing";

// jsdom has no layout, so it cannot say what is under a point
beforeEach(() => void (document.elementsFromPoint = () => []));
afterEach(() => void Reflect.deleteProperty(document, "elementsFromPoint"));

function setup() {
  const editor = createEditor(form());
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
  page.getBoundingClientRect = () => new DOMRect(0, 0, 800, 1131);
  const tap = (clientY = 100) => {
    const event = { target: page, pointerType: "touch", clientX: 100, clientY: 100, shiftKey: false };
    const press = startPress(context, event as unknown as PointerEvent)!;
    press.move({ ...event, clientY } as unknown as PointerEvent);
    press.end({ ...event, clientY } as unknown as PointerEvent);
  };
  return { editor, screen, context, page, tap };
}

describe("a finger on a page", () => {
  it("makes no field without a chosen type", () => {
    const { editor, tap } = setup();
    tap();
    tap(300);
    expect(editor.form.fields).toEqual([]);
  });

  it("places the chosen type with a tap and not with a swipe", () => {
    const { editor, screen, tap } = setup();
    screen.armed = "text";
    tap(300);
    expect(editor.form.fields).toEqual([]);
    tap();
    expect(editor.form.fields).toHaveLength(1);
  });
});

describe("a chosen type and a field that is there already", () => {
  function over() {
    const made = setup();
    made.editor.reset(form([field("a")]));
    const box = document.createElement("div");
    box.dataset.field = "a";
    box.dataset.place = "0";
    made.page.append(box);
    made.screen.armed = "signature";
    const drag = (to: number) => {
      const down = { target: box, pointerType: "mouse", clientX: 100, clientY: 150, shiftKey: false };
      const press = startPress(made.context, down as unknown as PointerEvent)!;
      const up = { ...down, clientX: to, clientY: to + 50 } as unknown as PointerEvent;
      press.move(up);
      press.end(up);
    };
    return { ...made, drag };
  }

  it("draws a new frame with a drag and leaves the old field where it is", () => {
    const { editor, drag } = over();
    drag(400);

    expect(editor.form.fields).toHaveLength(2);
    expect(editor.form.fields[0].places[0]).toMatchObject({ x: 0.1, y: 0.1 });
    expect(editor.form.fields[1].type).toBe("signature");
  });

  it("selects the old field with a click and makes nothing", () => {
    const { editor, drag } = over();
    drag(100);

    expect(editor.form.fields).toHaveLength(1);
    expect(editor.selection).toEqual(["a"]);
  });
});

describe("a movement that is interrupted", () => {
  it("changes neither the form nor the history", () => {
    const { editor, context, page } = setup();
    editor.reset(form([field("a")]));
    const box = document.createElement("div");
    box.dataset.field = "a";
    box.dataset.place = "0";
    page.append(box);
    const before = editor.form;
    const down = { target: box, pointerType: "mouse", clientX: 100, clientY: 100, shiftKey: false };
    const press = startPress(context, down as unknown as PointerEvent)!;
    // The pointer is lost: there is a move and no end
    press.move({ ...down, clientX: 300 } as unknown as PointerEvent);
    expect(editor.form).toBe(before);
    expect(editor.canUndo).toBe(false);
  });
});
