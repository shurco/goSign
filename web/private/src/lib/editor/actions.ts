// Removals, which tell what they took and offer to bring it back.
import { t } from "@/i18n/index.svelte";
import { copiesOf } from "./commands/duplicate";
import { addFields, dependents, removeFields } from "./commands/fields";
import { fieldsOnlyOn, removePage } from "./commands/pages";
import { removeRole } from "./commands/people";
import { pressedIndex, removePlace, type PlaceRef } from "./commands/places";
import type { Screen } from "./screen.svelte";
import type { Editor } from "./state.svelte";

export function removePageWithNotice(editor: Editor, screen: Screen, pageId: string): void {
  const count = fieldsOnlyOn(editor.form, pageId).length;
  if (editor.run(removePage(pageId))) {
    screen.removal = { message: t("layout.pageRemoved", { count }), form: editor.form };
  }
}

/** Takes away what an upload has found. The signers that its tags have added stay. */
export function removeFoundWithNotice(editor: Editor, screen: Screen, ids: readonly string[]): void {
  requestRemoval(editor, screen, ids, t("importNote.removed", { count: ids.length }));
}

/** Removes fields. Others that depend on them are asked about first. With a notice they can be brought back. */
export function requestRemoval(editor: Editor, screen: Screen, ids: readonly string[], notice?: string): void {
  const count = dependents(editor.form, ids).length;
  if (count) {
    screen.confirmRemoval = { ids: [...ids], count, notice };
  } else {
    removeNow(editor, screen, ids, notice);
  }
}

export function removeNow(editor: Editor, screen: Screen, ids: readonly string[], notice?: string): void {
  if (!editor.run(removeFields(ids))) {
    return;
  }
  if (notice) {
    screen.removal = { message: notice, form: editor.form };
  } else {
    screen.spoken = t("layout.removed", { count: ids.length });
  }
}

/** The one place that the cross takes: only of a single selected field with several of them. */
export function placeToRemove(editor: Editor, screen: Screen): PlaceRef | null {
  const field = editor.form.fields.find((candidate) => candidate.id === editor.selection.join());
  return field && field.places.length > 1 ? { fieldId: field.id, index: pressedIndex(field, screen.pressed) } : null;
}

/** The cross of the selection, Delete and Backspace. */
export function removeSelected(editor: Editor, screen: Screen): void {
  const place = placeToRemove(editor, screen);
  if (!place) {
    requestRemoval(editor, screen, editor.selection);
  } else if (editor.run(removePlace(place.fieldId, place.index), { select: [] })) {
    screen.pressed = null;
    screen.spoken = t("layout.placeRemoved");
  }
}

export function duplicate(editor: Editor, ids: readonly string[]): void {
  const sources = editor.form.fields.filter((field) => ids.includes(field.id));
  const copies = copiesOf(editor.form, sources, { roleId: editor.roleId });
  editor.run(addFields(copies), { select: copies.map((field) => field.id) });
}

export function removeRoleWithNotice(editor: Editor, screen: Screen, roleId: string): void {
  const count = editor.form.fields.filter((field) => field.role_id === roleId).length;
  if (editor.run(removeRole(roleId))) {
    screen.removal = { message: t("layout.signerRemoved", { count }), form: editor.form };
  }
}
