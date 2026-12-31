// The template in this tab: saving, the copy in the browser and changes of somebody else.
import { goto } from "$app/navigation";
import { t } from "@/i18n/index.svelte";
import { ApiError } from "@/services/api";
import { sessionIds } from "@/utils/auth";
import { loadTemplate, saveAsCopy, saveTemplate, type PageDocument, type TemplateData } from "./api";
import { createAutosave } from "./autosave.svelte";
import { draftKey, readDraft, removeDraft, removeOwnDraft, sameForm, writeDraft } from "./drafts";
import type { Form } from "./form";
import type { Editor } from "./state.svelte";

/** The template as the editor holds it: its name is the title of the form. */
const formOf = (template: TemplateData): Form => ({ ...template.content, title: template.name });

/**
 * Saves, and takes a refusal for a success if the server already has what this tab has sent: the answer
 * to a write can be lost on the way back.
 */
function writer(id: string) {
  let unanswered: Form[] = [];

  async function write(form: Form, revision: number): Promise<number> {
    try {
      const next = await saveTemplate(id, form, revision);
      unanswered = [];
      return next;
    } catch (error) {
      if (!(error instanceof ApiError) || error.status !== 409) {
        unanswered.push(form);
        throw error;
      }
      const server = await loadTemplate(id).catch(() => null);
      if (server && sameForm(formOf(server), form)) {
        unanswered = [];
        return server.revision;
      }
      // An earlier write got through, and the newer changes go on top of it
      if (server && unanswered.some((sent) => sameForm(formOf(server), sent))) {
        unanswered = [];
        return write(form, server.revision);
      }
      throw error;
    }
  }

  return write;
}

export function createSession(template: TemplateData, editor: Editor, pictures: (documents: PageDocument[]) => void) {
  const { id } = template;
  const { user, organization } = sessionIds();
  const key = draftKey(organization, user, id);
  const found = readDraft(key);
  const saved = found && sameForm(found.form, editor.form);
  if (saved) {
    removeDraft(key);
  }
  let offer = $state.raw(found && !saved ? found : null);
  let problem = $state("");

  const autosave = createAutosave({
    form: () => editor.form,
    revision: template.revision,
    write: writer(id),
    // While an older copy waits for an answer, it is not written over
    keep: (form, revision) => offer || writeDraft(key, form, revision),
    drop: () => offer || removeOwnDraft(key)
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
        editor.reset(formOf(next));
        // The other one may have added pages
        pictures(next.documents ?? []);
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
