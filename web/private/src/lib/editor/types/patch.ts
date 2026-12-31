import { updateField } from "../commands/fields";
import type { Field, Look } from "../form";
import type { Editor } from "../state.svelte";

/** A change in the settings. What is typed into one input until it is left is one step of undo. */
export function patch(editor: Editor, field: Field, change: Partial<Field>, input = ""): void {
  editor.run(updateField(field.id, change), input ? { merge: { key: `${input}:${field.id}` } } : {});
}

export function patchLook(editor: Editor, field: Field, look: Partial<Look>, input = ""): void {
  patch(editor, field, { look: { ...field.look, ...look } }, input);
}

/** An empty input of a number is no limit. */
export function toNumber(text: string): number | null {
  const number = Number(text.replace(",", "."));
  return text.trim() && Number.isFinite(number) ? number : null;
}
