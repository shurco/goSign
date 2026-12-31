// The value of the author typed right on the page. It opens once it is clear that no second click
// follows: a double click goes to the name.
import { flushSync } from "svelte";
import type { PlaceRef } from "./commands/places";
import { SIGNING_DATE, type Field } from "./form";
import type { Screen } from "./screen.svelte";
import type { Editor } from "./state.svelte";

export const DOUBLE_CLICK_MS = 500;

/** The date of signing is not typed, and the other types have no value to type. */
export function canEditValue(field: Field): boolean {
  return ["text", "number", "date", "cells"].includes(field.type) && field.default !== SIGNING_DATE;
}

export function createValueEdit(editor: Editor, screen: Screen) {
  let tapped: { ref: PlaceRef; touch: boolean } | null = null;
  let timer: ReturnType<typeof setTimeout> | undefined;

  function open({ fieldId, index }: PlaceRef): void {
    const field = editor.form.fields.find((candidate) => candidate.id === fieldId);
    if (field && canEditValue(field) && editor.selection.join() === fieldId) {
      screen.editing = { fieldId, index };
    }
  }

  return {
    /** A press on the only selected field has ended without a move. Its click follows. */
    tap(ref: PlaceRef, touch: boolean): void {
      tapped = { ref, touch };
    },
    click(): void {
      if (!tapped) {
        return;
      }
      const { ref, touch } = tapped;
      tapped = null;
      // A phone shows its keyboard only for a focus that the touch itself has asked for
      if (touch) {
        flushSync(() => open(ref));
      } else {
        timer = setTimeout(open, DOUBLE_CLICK_MS, ref);
      }
    },
    /** Another press, a double click or a key: the input is not wanted any more. */
    cancel(): void {
      clearTimeout(timer);
      tapped = null;
    }
  };
}

export type ValueEdit = ReturnType<typeof createValueEdit>;
