// The copy of unsaved changes that the browser keeps. The key names the organization, the user and
// the template, so one tab cannot mix them up.
import type { Form } from "./form";

const PREFIX = "editor-draft:";

export interface Draft {
  form: Form;
  /** The revision that the changes were made on */
  revision: number;
  at: number;
}

export function draftKey(organization: string, user: string, templateId: string): string {
  return `${PREFIX}${organization}:${user}:${templateId}`;
}

export function writeDraft(key: string, form: Form, revision: number): void {
  try {
    localStorage.setItem(key, JSON.stringify({ form, revision, at: Date.now() } satisfies Draft));
  } catch (error) {
    console.error("Failed to keep a copy of the changes:", error); // the storage is full or closed
  }
}

export function readDraft(key: string): Draft | null {
  try {
    const draft = JSON.parse(localStorage.getItem(key) ?? "null") as Draft | null;
    return draft?.form && Array.isArray(draft.form.fields) ? draft : null;
  } catch {
    return null;
  }
}

export function removeDraft(key: string): void {
  localStorage.removeItem(key);
}

/** On sign-out: the next user of this browser must not see them. */
export function clearDrafts(): void {
  Object.keys(localStorage)
    .filter((key) => key.startsWith(PREFIX))
    .forEach(removeDraft);
}
