import { flushSync, mount, unmount } from "svelte";
import { beforeAll, describe, expect, it, vi } from "vitest";
import FieldBox from "./FieldBox.svelte";
import { field, form } from "./testing";

beforeAll(() =>
  vi.stubGlobal(
    "ResizeObserver",
    class {
      observe() {}
      unobserve() {}
      disconnect() {}
    }
  )
);

function textOf(value: string, editable: boolean): string {
  const made = form([field("a", "number", { name: "Rent", default: value, look: { ...field("a").look } })]);
  const target = document.body.appendChild(document.createElement("div"));
  const own = made.fields[0];
  const props = { form: made, field: own, place: own.places[0], index: 0, editable };
  const component = mount(FieldBox, { target, props });
  flushSync();
  const text = target.textContent!.trim();
  void unmount(component);
  target.remove();
  return text;
}

describe("a field on a page", () => {
  it("shows its name without a value and the value with one, in the editor and in the view", () => {
    for (const editable of [true, false]) {
      expect(textOf("", editable)).toBe("Rent");
      expect(textOf("42", editable)).toBe("42");
    }
  });
});
