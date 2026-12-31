// The copy of unsaved changes that the browser keeps. The key names the organization, the user and
// the template, so one tab cannot mix them up.
import type { Form } from "./form";

const PREFIX = "editor-draft:";
/** Two tabs of one template share the key, so a copy says which of them wrote it */
const TAB = Math.random().toString(36).slice(2);

export interface Draft {
  form: Form;
  /** The revision that the changes were made on */
  revision: number;
  at: number;
  tab?: string;
}

/** One text for a form, however the browser and the server have written it. */
function canonical(form: Form): string {
  return JSON.stringify({ ...form, title: form.title.trim(), timezone: "" }, (key, value: unknown) => {
    // The server writes these two into every place
    if ((key === "option_id" && value === "") || (key === "cells" && value === 0)) {
      return undefined;
    }
    // It keeps six digits of a coordinate
    if (["x", "y", "w", "h"].includes(key) && typeof value === "number") {
      return Math.round(value * 1e6) / 1e6;
    }
    if (!value || typeof value !== "object" || Array.isArray(value)) {
      return value;
    }
    return Object.fromEntries(Object.entries(value).sort(([a], [b]) => a.localeCompare(b)));
  });
}

export const sameForm = (a: Form, b: Form): boolean => canonical(a) === canonical(b);

export function draftKey(organization: string, user: string, templateId: string): string {
  return `${PREFIX}${organization}:${user}:${templateId}`;
}

export function writeDraft(key: string, form: Form, revision: number): void {
  try {
    localStorage.setItem(key, JSON.stringify({ form, revision, at: Date.now(), tab: TAB } satisfies Draft));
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

/** After a save of this tab: the unsaved copy of another one stays. */
export function removeOwnDraft(key: string): void {
  if (readDraft(key)?.tab === TAB) {
    removeDraft(key);
  }
}

/** On sign-out: the next user of this browser must not see them. */
export function clearDrafts(): void {
  Object.keys(localStorage)
    .filter((key) => key.startsWith(PREFIX))
    .forEach(removeDraft);
}
