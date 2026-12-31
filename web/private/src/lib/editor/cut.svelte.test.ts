import { expect, it } from "vitest";
import { onClipboard } from "./keyboard";
import { createPlacing } from "./placing";
import { Screen } from "./screen.svelte";
import { createEditor } from "./state.svelte";
import { field, form } from "./testing";
import { createValueEdit } from "./inline";

it("asks before a cut takes a field that others depend on", () => {
  const when = [{ field_id: "a", op: "is_not_empty" as const, value: null }];
  const editor = createEditor(
    form([field("a"), field("b", "text", { rules: [{ action: "show", match: "all", when }] })])
  );
  const screen = new Screen();
  const values = createValueEdit(editor, screen);
  const context = { editor, screen, values, placing: createPlacing(editor, screen), ratio: () => Math.SQRT2 };
  editor.select(["a"]);
  const event = new Event("cut", { cancelable: true });
  Object.defineProperty(event, "clipboardData", { value: { setData: () => {} } });
  Object.defineProperty(event, "target", { value: document.body });
  onClipboard(context, "o1", event as ClipboardEvent);
  expect(screen.confirmRemoval).toEqual({ ids: ["a"], count: 1 });
  expect(editor.form.fields).toHaveLength(2);
});
