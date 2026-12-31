// The template in this tab: saving, the copy in the browser and changes of somebody else.
import { goto } from "$app/navigation";
import { t } from "@/i18n/index.svelte";
import { sessionIds } from "@/utils/auth";
import { loadTemplate, saveAsCopy, saveTemplate, type TemplateData } from "./api";
import { createAutosave } from "./autosave.svelte";
import { draftKey, readDraft, removeDraft, writeDraft, type Draft } from "./drafts";
import type { Editor } from "./state.svelte";

function differs(draft: Draft, saved: TemplateData["content"]): boolean {
  return JSON.stringify(draft.form) !== JSON.stringify(saved);
}

export function createSession(template: TemplateData, editor: Editor) {
  const { id } = template;
  const { user, organization } = sessionIds();
  const key = draftKey(organization, user, id);
  const found = readDraft(key);
  let offer = $state.raw(found && differs(found, editor.form) ? found : null);
  let problem = $state("");

  const autosave = createAutosave({
    form: () => editor.form,
    revision: template.revision,
    write: (form, revision) => saveTemplate(id, form, revision),
    // While an older copy waits for an answer, it is not written over
    keep: (form, revision) => offer || writeDraft(key, form, revision),
    drop: () => offer || removeDraft(key)
  });

  return {
    organization,
    autosave,
    /** A copy from this browser that has not reached the server */
    get offer() {
      return offer;
    },
    /** Why the conflict could not be solved */
    get problem() {
      return problem;
    },
    restore(): void {
      const draft = offer!;
      offer = null;
      // Changes of an older revision end in the question about somebody else's changes
      autosave.reset(editor.form, draft.revision);
      editor.run(() => draft.form);
    },
    discard(): void {
      offer = null;
      removeDraft(key);
    },
    async openNew(): Promise<void> {
      problem = "";
      try {
        const next = await loadTemplate(id);
        editor.reset({ ...next.content, title: next.name });
        autosave.reset(editor.form, next.revision);
        removeDraft(key);
      } catch (error) {
        console.error("Failed to load the new version:", error);
        problem = t("errors.loadFailed");
      }
    },
    async keepMine(): Promise<void> {
      problem = "";
      try {
        const name = t("templates.copyName", { name: [...editor.form.title].slice(0, 230).join("") });
        const copy = await saveAsCopy(id, name, editor.form);
        removeDraft(key);
        autosave.reset(editor.form, autosave.revision);
        await goto(`/templates/${copy}/edit`);
      } catch (error) {
        console.error("Failed to save a copy:", error);
        problem = t("layout.save.copyFailed");
      }
    }
  };
}

export type Session = ReturnType<typeof createSession>;
