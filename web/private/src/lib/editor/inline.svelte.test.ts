import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { canEditValue, createValueEdit, DOUBLE_CLICK_MS } from "./inline";
import { createPlacing } from "./placing";
import { startPress } from "./pointer";
import { Screen } from "./screen.svelte";
import { createEditor } from "./state.svelte";
import { field, form } from "./testing";
import ValueInput from "./ValueInput.svelte";
import { SIGNING_DATE } from "./form";

function setup() {
  const editor = createEditor(form([field("a")]));
  const screen = new Screen();
  const values = createValueEdit(editor, screen);
  const context = { editor, screen, values, placing: createPlacing(editor, screen), ratio: () => Math.SQRT2 };
  const page = document.createElement("section");
  page.dataset.page = "p1";
  page.getBoundingClientRect = () => new DOMRect(0, 0, 800, 1131);
  page.innerHTML = '<div data-field="a" data-place="0"></div>';
  const event = { target: page.firstChild, pointerType: "mouse", clientX: 100, clientY: 100, shiftKey: false };
  const click = () => {
    values.cancel();
    const press = startPress(context, event as unknown as PointerEvent)!;
    press.end(event as unknown as PointerEvent);
    values.click();
  };
  return { editor, screen, values, click };
}

beforeEach(() => vi.useFakeTimers());
afterEach(() => vi.useRealTimers());

describe("a click on a field", () => {
  it("only selects at first, and opens the input of a selected one", () => {
    const { editor, screen, click } = setup();
    click();
    vi.advanceTimersByTime(DOUBLE_CLICK_MS);
    expect(editor.selection).toEqual(["a"]);
    expect(screen.editing).toBeNull();
    click();
    vi.advanceTimersByTime(DOUBLE_CLICK_MS);
    expect(screen.editing).toEqual({ fieldId: "a", index: 0 });
  });

  it("opens nothing when a second click makes it a double click", () => {
    const { screen, values, click } = setup();
    click();
    click();
    values.cancel(); // what the double click does
    vi.advanceTimersByTime(DOUBLE_CLICK_MS);
    expect(screen.editing).toBeNull();
  });
});

describe("a value that is typed on the page", () => {
  it.each(["signature", "checkbox"] as const)("is not asked for %s", (type) => {
    expect(canEditValue(field("a", type))).toBe(false);
  });

  it("is not asked for the date of signing", () => {
    expect(canEditValue(field("a", "date", { default: SIGNING_DATE }))).toBe(false);
  });

  function type(key: string) {
    const editor = createEditor(form([field("a")]));
    const onclose = vi.fn();
    const target = document.body.appendChild(document.createElement("div"));
    const own = editor.form.fields[0];
    const component = mount(ValueInput, { target, props: { editor, field: own, place: own.places[0], onclose } });
    flushSync();
    const input = target.querySelector("input")!;
    input.value = "Ann";
    input.dispatchEvent(new Event("input", { bubbles: true }));
    input.dispatchEvent(new KeyboardEvent("keydown", { key, bubbles: true, cancelable: true }));
    flushSync();
    void unmount(component);
    target.remove();
    return { editor, onclose };
  }

  it("is written by Enter in one step", () => {
    const { editor, onclose } = type("Enter");
    expect(editor.form.fields[0].default).toBe("Ann");
    expect(onclose).toHaveBeenCalledOnce();
    editor.undo();
    expect(editor.canUndo).toBe(false);
  });

  it("is dropped by Escape", () => {
    const { editor } = type("Escape");
    expect(editor.form.fields[0].default).toBe("");
    expect(editor.canUndo).toBe(false);
  });
});
