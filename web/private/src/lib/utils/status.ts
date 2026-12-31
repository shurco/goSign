import type { DocumentItem, DocumentSigner } from "@/components/documents/documents";
import { t, te } from "@/i18n/index.svelte";

export type BadgeVariant = "ghost" | "primary" | "success" | "warning" | "error" | "info";

function normalizeStatus(status: unknown): string {
  return String(status || "")
    .trim()
    .toLowerCase();
}

// Use a single i18n namespace for all statuses coming from backend.
// This keeps translations consistent across dashboard, submissions, and modals.
export function getI18nStatusKey(status: unknown): string {
  return `status.${normalizeStatus(status)}`;
}

/** Human-readable status: translated when a key exists, raw value otherwise. */
export function statusLabel(status: unknown): string {
  const key = getI18nStatusKey(status);
  return te(key) ? t(key) : String(status || "");
}

export function getBadgeVariantForSubmissionStatus(status: unknown): BadgeVariant {
  const s = normalizeStatus(status);
  switch (s) {
    case "draft":
      return "ghost";
    case "pending":
      return "warning";
    case "in_progress":
      return "info";
    case "completed":
      return "success";
    case "declined":
      return "error";
    case "expired":
      return "error";
    case "cancelled":
      return "ghost";
    default:
      return "ghost";
  }
}

export function getBadgeVariantForSubmitterStatus(status: unknown): BadgeVariant {
  const s = normalizeStatus(status);
  switch (s) {
    case "pending":
      return "warning";
    case "opened":
      return "info";
    case "completed":
      return "success";
    case "declined":
      return "error";
    default:
      return "ghost";
  }
}

// The documents of /v1/documents. The colour of a band has a meaning, see lib/ui/tokens.css.

export type DocumentTone = "red" | "yellow" | "lilac" | "mint" | "ink" | "plain";
export type DocumentAction = "sign" | "remind" | "send" | "download" | "repeat";

const DAY_MS = 86_400_000;
const UNOPENED_DAYS = 3;

/** Signers who can sign now. */
export function currentSigners(doc: DocumentItem): DocumentSigner[] {
  return doc.status === "sent" ? doc.signers.filter((s) => s.state === "invited" || s.state === "opened") : [];
}

/** The signer who is the user, if it is their turn. */
export function myTurn(doc: DocumentItem): DocumentSigner | undefined {
  return currentSigners(doc).find((s) => s.is_me);
}

/** Days for which somebody else has not opened the document, 0 if it is less than three. */
export function unopenedDays(doc: DocumentItem, now: number): number {
  if (myTurn(doc) || !doc.last_event || !currentSigners(doc).some((s) => s.state === "invited")) {
    return 0;
  }
  const days = Math.floor((now - Date.parse(doc.last_event.at)) / DAY_MS);
  return days >= UNOPENED_DAYS ? days : 0;
}

export function documentTone(doc: DocumentItem, now: number): DocumentTone {
  switch (doc.status) {
    case "draft":
      return "plain";
    case "sent":
      return myTurn(doc) ? "red" : unopenedDays(doc, now) ? "yellow" : "lilac";
    case "completed":
      return "mint";
    default:
      return "ink";
  }
}

/** The action of a row. Without the right to write, only a finished file can be taken. */
export function documentAction(doc: DocumentItem, canWrite: boolean): DocumentAction | null {
  if (doc.status === "completed") {
    return "download";
  }
  if (!canWrite) {
    return null;
  }
  switch (doc.status) {
    case "draft":
      return "send";
    case "sent":
      return myTurn(doc) ? "sign" : "remind";
    default:
      return "repeat";
  }
}
