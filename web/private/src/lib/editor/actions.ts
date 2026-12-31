// Removals, which tell what they took and offer to bring it back.
import { t } from "@/i18n/index.svelte";
import { fieldsOnlyOn, removePage } from "./commands/pages";
import type { Screen } from "./screen.svelte";
import type { Editor } from "./state.svelte";

export function removePageWithNotice(editor: Editor, screen: Screen, pageId: string): void {
  const count = fieldsOnlyOn(editor.form, pageId).length;
  if (editor.run(removePage(pageId))) {
    screen.removal = { message: t("layout.pageRemoved", { count }), form: editor.form };
  }
}
