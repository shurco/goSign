// What the editor asks the server.
import { apiGet, apiPost, apiPut } from "@/services/api";
import { pdfForm } from "@/utils/file";
import type { Form, Page } from "./form";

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
  documents: PageDocument[];
  warnings?: string[];
}

export async function loadTemplate(id: string): Promise<TemplateData> {
  return (await apiGet<TemplateData>(`/templates/${encodeURIComponent(id)}`)).data;
}

export async function uploadPages(id: string, file: File): Promise<UploadedPages> {
  return (await apiPost<UploadedPages>(`/templates/${encodeURIComponent(id)}/pages`, pdfForm(file, {}))).data;
}

/** Resolves with the new revision. An empty name stays as the server has it. */
export async function saveTemplate(id: string, content: Form, revision: number): Promise<number> {
  const name = content.title.trim();
  const body = { content, revision, ...(name ? { name } : {}) };
  return (await apiPut<{ revision: number }>(`/templates/${encodeURIComponent(id)}`, body)).data.revision;
}

/** A copy of the template that gets the given form. Resolves with its id. */
export async function saveAsCopy(id: string, name: string, content: Form): Promise<string> {
  const copy = (await apiPost<{ id: string }>(`/templates/${encodeURIComponent(id)}/copy`, { name })).data.id;
  const { revision } = await loadTemplate(copy);
  await saveTemplate(copy, { ...content, title: name }, revision);
  return copy;
}
