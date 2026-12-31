// Removals, which tell what they took and offer to bring it back.
import { t } from "@/i18n/index.svelte";
import { copiesOf } from "./commands/duplicate";
import { addFields, dependents, removeFields } from "./commands/fields";
import { fieldsOnlyOn, removePage } from "./commands/pages";
import { removeRole } from "./commands/people";
import type { Screen } from "./screen.svelte";
import type { Editor } from "./state.svelte";

export function removePageWithNotice(editor: Editor, screen: Screen, pageId: string): void {
  const count = fieldsOnlyOn(editor.form, pageId).length;
  if (editor.run(removePage(pageId))) {
    screen.removal = { message: t("layout.pageRemoved", { count }), form: editor.form };
  }
}

/** Removes fields. Others that depend on them are asked about first. */
export function requestRemoval(editor: Editor, screen: Screen, ids: readonly string[]): void {
  const count = dependents(editor.form, ids).length;
  if (count) {
    screen.confirmRemoval = { ids: [...ids], count };
  } else {
    removeNow(editor, screen, ids);
  }
}

export function removeNow(editor: Editor, screen: Screen, ids: readonly string[]): void {
  if (editor.run(removeFields(ids))) {
    screen.spoken = t("layout.removed", { count: ids.length });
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
