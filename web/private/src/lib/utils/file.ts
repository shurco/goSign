// Small reusable file helpers (browser-side)

import { getLocale, t } from "@/i18n/index.svelte";
import { apiError, ApiError } from "@/services/api";
import { apiUrl } from "@/services/api-base";
import { toast, toastError } from "@/ui/toast.svelte";
import { fetchWithAuth } from "@/utils/auth";

/** The largest PDF file that the server takes, see pkg/pdf/engine. */
const MAX_PDF_BYTES = 50 * 1024 * 1024;

/** The size of a file as the language of the screen writes it. */
export function sizeText(bytes: number): string {
  const large = bytes >= 1024 * 1024;
  const options: Intl.NumberFormatOptions = {
    style: "unit",
    unit: large ? "megabyte" : "kilobyte",
    maximumFractionDigits: large ? 1 : 0
  };
  return new Intl.NumberFormat(getLocale(), options).format(large ? bytes / 1024 / 1024 : Math.max(1, bytes / 1024));
}

/** Why a file is not sent to the server at all, null if it may be a PDF that the server takes. */
export function pdfRefusal(file: File): string | null {
  if (file.type !== "application/pdf" && !/\.pdf$/i.test(file.name)) {
    return t("templates.invalidFileType");
  }
  return file.size > MAX_PDF_BYTES ? t("templates.pdfErrors.pdf_too_large") : null;
}

/** The body of an upload of a PDF file. */
export function pdfForm(file: File, fields: Record<string, string>): FormData {
  const form = new FormData();
  for (const [name, value] of Object.entries(fields)) {
    form.append(name, value);
  }
  form.append("file", file);
  return form;
}

/** Why the server has refused a PDF file, in the language of the user. */
export function uploadErrorText(error: unknown, fallback: string): string {
  if (error instanceof ApiError && error.code?.startsWith("pdf_")) {
    return t(`templates.pdfErrors.${error.code}`, { field: error.data?.field });
  }
  return (error as Error | undefined)?.message || fallback;
}

/** Tells what an imported file has lost or may show wrong. */
export function alertUploadWarnings(warnings: string[] | undefined): void {
  if (warnings?.length) {
    toast(warnings.map((warning) => t(`templates.pdfWarnings.${warning}`)).join("\n"), { keep: true });
  }
}

/**
 * Open a Blob in a new tab/window.
 * Useful for authenticated fetch flows (blob URLs keep auth out of the URL).
 */
export function openBlobInNewTab(blob: Blob): void {
  const url = URL.createObjectURL(blob);
  window.open(url, "_blank", "noopener,noreferrer");
  // Revoke later to avoid breaking viewers that load progressively.
  window.setTimeout(() => URL.revokeObjectURL(url), 60_000);
}

/** A file of the server, null if it refuses: the bar tells why. Binary, so not the JSON helpers. */
async function fetchFile(path: string, type = "application/pdf"): Promise<Blob | null> {
  try {
    const res = await fetchWithAuth(apiUrl(path), { method: "GET" });
    if (!res.ok) {
      toastError(await apiError(res));
      return null;
    }
    return new Blob([await res.arrayBuffer()], { type });
  } catch (e) {
    console.error("Failed to load a file:", e);
    toastError(e);
    return null;
  }
}

/** Open the completed (signed) PDF of a submission in a new tab. */
export async function openCompletedDocument(submissionId: string): Promise<void> {
  const id = String(submissionId || "");
  if (!id) {
    return;
  }
  const pdf = await fetchFile(`/signing-links/${encodeURIComponent(id)}/document`);
  if (pdf) {
    openBlobInNewTab(pdf);
  }
}

/** Saves a file under a name. */
function save(blob: Blob, name: string): void {
  const link = document.createElement("a");
  link.href = URL.createObjectURL(blob);
  link.download = name;
  link.click();
  window.setTimeout(() => URL.revokeObjectURL(link.href), 60_000);
}

/** Save the finished PDF of a document under its title. */
export async function downloadDocument(id: string, title: string): Promise<void> {
  const pdf = await fetchFile(`/documents/${encodeURIComponent(id)}/file`);
  if (pdf) {
    save(pdf, `${title}.pdf`);
  }
}

/** Save a file that a signer has attached. Never shown in the browser: anybody could have made it. */
export async function downloadAttachment(fileId: string, name: string): Promise<void> {
  const file = await fetchFile(`/files/${encodeURIComponent(fileId)}`, "application/octet-stream");
  if (file) {
    save(file, name);
  }
}
