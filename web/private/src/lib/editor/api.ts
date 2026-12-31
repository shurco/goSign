// What the editor asks the server.
import { apiGet, apiPost } from "@/services/api";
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
