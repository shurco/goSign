// What the editor asks the server.
import { apiDelete, apiGet, apiPost, apiPut } from "@/services/api";
import { pdfForm } from "@/utils/file";
import type { Field, Form, Page } from "./form";
import type { ImportSummary } from "./import-note.svelte";

export interface PagePicture {
  id: string;
  filename: string;
  url: string;
  thumb_url: string;
  metadata: { width: number; height: number };
}

export interface PageDocument {
  id: string;
  preview_images: PagePicture[];
}

export interface TemplateData {
  id: string;
  name: string;
  category?: string;
  content: Form;
  revision: number;
  documents: PageDocument[] | null;
}

export interface UploadedPages {
  pages: Page[];
  /** Of the PDF form of the file and its tags; they have no signer yet */
  fields?: Field[];
  /** By the id of a field the signer that its tag names: a name, or a number from 1 */
  field_signers?: Record<string, string>;
  documents: PageDocument[];
  warnings?: string[];
  import?: ImportSummary;
}

export async function loadTemplate(id: string): Promise<TemplateData> {
  return (await apiGet<TemplateData>(`/templates/${encodeURIComponent(id)}`)).data;
}

export async function uploadPages(id: string, file: File): Promise<UploadedPages> {
  return (await apiPost<UploadedPages>(`/templates/${encodeURIComponent(id)}/pages`, pdfForm(file, {}))).data;
}

/** A browser lets a request outlive its tab only up to 64 KB, a larger one is refused at once. */
const KEEPALIVE_BYTES = 60_000;

/** Resolves with the new revision. An empty name stays as the server has it. */
export async function saveTemplate(id: string, content: Form, revision: number): Promise<number> {
  const name = content.title.trim();
  const body = { content, revision, ...(name ? { name } : {}) };
  const keepalive = new Blob([JSON.stringify(body)]).size <= KEEPALIVE_BYTES;
  const path = `/templates/${encodeURIComponent(id)}`;
  return (await apiPut<{ revision: number }>(path, body, { keepalive })).data.revision;
}

/** A copy of the template that gets the given form. Resolves with its id. */
export async function saveAsCopy(id: string, name: string, content: Form): Promise<string> {
  const copy = (await apiPost<{ id: string }>(`/templates/${encodeURIComponent(id)}/copy`, { name })).data.id;
  try {
    const { revision } = await loadTemplate(copy);
    await saveTemplate(copy, { ...content, title: name }, revision);
  } catch (error) {
    // Without the changes it is not the copy that was asked for, and each new press would leave one more
    await apiDelete(`/templates/${encodeURIComponent(copy)}`).catch(() => {});
    throw error;
  }
  return copy;
}
