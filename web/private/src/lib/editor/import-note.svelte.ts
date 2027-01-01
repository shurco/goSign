// What the last upload of a file has given a template, for the band under the header of the editor.
import type { Template } from "@/models";
import { apiPost } from "@/services/api";
import { alertUploadWarnings, pdfForm } from "@/utils/file";
import { addPages } from "./commands/pages";
import type { UploadedPages } from "./api";
import type { Editor } from "./state.svelte";

/** A tag that has not become a field, see internal/pdfimport. */
export interface ImportProblem {
  code: string;
  page: number;
  page_id?: string;
  /** The tag as it is in the file */
  text: string;
  /** Its place in parts 0..1 of the page */
  x: number;
  y: number;
  w: number;
  h: number;
}

/** The `import` of an upload answer. The server leaves it out when it has nothing to tell. */
export interface ImportSummary {
  form_fields: number;
  tag_fields: number;
  problems?: ImportProblem[];
}

export interface ImportNote {
  summary: ImportSummary;
  /** Ids of the fields that the upload has added */
  fields: string[];
  /** Ids of the pages that it has added: without any of them the note is about nothing */
  pages: string[];
  /** The fields of the file are in the template already, so they were not added again */
  repeated: boolean;
}

// Neither is read by a screen that has to follow its changes
/* eslint-disable svelte/prefer-svelte-reactivity */
/** New templates made from a file, until their editor opens */
const made = new Map<string, { summary?: ImportSummary; key: string }>();
/** Ids of the fields that a file has given a template */
const given = new Map<string, string[]>();
/* eslint-enable svelte/prefer-svelte-reactivity */

/**
 * The same file chosen again has the same size, time of change and name. Kept in the tab only: after a reload
 * a file that is added again gives its fields again.
 */
const keyOf = (templateId: string, file: File) => `${templateId}/${file.size}/${file.lastModified}/${file.name}`;

/** For a screen that has made a template of a file, before its editor opens. */
export function keepImport(templateId: string, file: File, summary: ImportSummary | undefined): void {
  made.set(templateId, { summary, key: keyOf(templateId, file) });
}

/** Makes a template of a PDF file, tells what the file has lost and keeps what it has given for the editor. */
export async function templateFromFile(file: File, fields: Record<string, string>): Promise<Template> {
  const { data } = await apiPost<Template & { warnings?: string[]; import?: ImportSummary }>(
    "/templates/from-file",
    pdfForm(file, fields)
  );
  alertUploadWarnings(data.warnings);
  keepImport(data.id, file, data.import);
  return data;
}

export function createImportNote(templateId: string, editor: Editor) {
  const first = made.get(templateId);
  made.delete(templateId);
  let note = $state.raw<ImportNote | null>(null);
  let marked = $state.raw<ImportProblem | null>(null);

  // A new template has nothing but what its file has given
  if (first) {
    const fields = editor.form.fields.map((field) => field.id);
    given.set(first.key, fields);
    if (first.summary) {
      note = { summary: first.summary, fields, pages: editor.form.pages.map((page) => page.id), repeated: false };
    }
  }

  const present = (ids: string[]) => editor.form.fields.map((field) => field.id).filter((id) => ids.includes(id));
  const shown = $derived(note && editor.form.pages.some((page) => note!.pages.includes(page.id)) ? note : null);
  const found = $derived(shown ? present(shown.fields) : []);

  return {
    get note() {
      return shown;
    },
    /** The fields of the upload that are still in the form */
    get found() {
      return found;
    },
    /** The problem whose place is outlined on its page */
    get marked() {
      return shown && marked;
    },
    /** Adds the pages of an uploaded file with their fields, unless the form has the fields of this file. */
    add(file: File, added: UploadedPages): void {
      const key = keyOf(templateId, file);
      const repeated = !!added.fields?.length && present(given.get(key) ?? []).length > 0;
      const fields = repeated ? [] : (added.fields ?? []);
      editor.run(addPages(added.pages, fields, added.field_signers));
      if (fields.length) {
        given.set(
          key,
          fields.map((field) => field.id)
        );
      }
      marked = null;
      note = added.import
        ? {
            summary: added.import,
            fields: fields.map((field) => field.id),
            pages: added.pages.map((page) => page.id),
            repeated
          }
        : null;
    },
    /** A copy each time, so that a second press shows the place again */
    mark: (problem: ImportProblem) => (marked = { ...problem }),
    dismiss(): void {
      note = null;
      marked = null;
    }
  };
}

export type Imports = ReturnType<typeof createImportNote>;
