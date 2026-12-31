import { describe, expect, it } from "vitest";
import { createPlacing } from "./placing";
import { startPress } from "./pointer";
import { Screen } from "./screen.svelte";
import { createEditor } from "./state.svelte";
import { form } from "./testing";

function setup() {
  const editor = createEditor(form());
  const screen = new Screen();
  const context = { editor, screen, placing: createPlacing(editor, screen), ratio: () => Math.SQRT2 };
  const page = document.createElement("section");
  page.dataset.page = "p1";
  page.getBoundingClientRect = () => new DOMRect(0, 0, 800, 1131);
  const tap = (clientY = 100) => {
    const event = { target: page, pointerType: "touch", clientX: 100, clientY: 100, shiftKey: false };
    const press = startPress(context, event as unknown as PointerEvent)!;
    press.move({ ...event, clientY } as unknown as PointerEvent);
    press.end({ ...event, clientY } as unknown as PointerEvent);
  };
  return { editor, screen, tap };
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
