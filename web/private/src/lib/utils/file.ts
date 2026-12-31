// Small reusable file helpers (browser-side)

import { t } from "@/i18n/index.svelte";
import { ApiError } from "@/services/api";
import { apiUrl } from "@/services/api-base";
import { fetchWithAuth } from "@/utils/auth";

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
    alert(warnings.map((warning) => t(`templates.pdfWarnings.${warning}`)).join("\n"));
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

/**
 * Download the completed (signed) PDF of a submission and open it in a new tab.
 * Binary response, so it uses fetchWithAuth directly instead of the JSON api helpers.
 */
export async function openCompletedDocument(submissionId: string): Promise<void> {
  const id = String(submissionId || "");
  if (!id) {
    return;
  }
  try {
    const res = await fetchWithAuth(apiUrl(`/signing-links/${encodeURIComponent(id)}/document`), { method: "GET" });
    if (res.status === 409) {
      const { code } = await res.json().catch(() => ({}));
      alert(t(`submissionStatus.errors.${code === "seal_failed" ? "sealFailed" : "notCompletedYet"}`));
      return;
    }
    if (res.status === 404) {
      alert(t("errors.notFound"));
      return;
    }
    if (!res.ok) {
      alert(t("submissionStatus.errors.failedToLoadDocument"));
      return;
    }
    const buf = await res.arrayBuffer();
    openBlobInNewTab(new Blob([buf], { type: "application/pdf" }));
  } catch (e) {
    console.error("Failed to open completed document:", e);
    alert(t("submissionStatus.errors.failedToLoadDocument"));
  }
}
