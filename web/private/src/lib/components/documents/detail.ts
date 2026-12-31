// One document of /v1/documents/:id with its journal, and what its page can do with it.

import type { DocumentItem, DocumentSigner } from "@/components/documents/documents";
import { apiGet } from "@/services/api";

export interface AttachedFile {
  file_id: string;
  field_id: string;
  name: string;
  size: number;
  sha256: string;
}

export interface SignerDetail {
  id: string;
  role_id: string;
  /** 1, 2, 3 one after another, the same number for those who sign at once */
  position: number;
  name: string;
  email: string;
  phone: string;
  delivery: "email" | "link";
  state: DocumentSigner["state"];
  invited_at: string | null;
  opened_at: string | null;
  signed_at: string | null;
  declined_at: string | null;
  decline_reason: string;
  /** Of the last thing they did, with the place */
  ip: string;
  location: string;
  method?: string;
  files?: AttachedFile[];
}

export interface DocumentDetail {
  id: string;
  title: string;
  status: DocumentItem["status"];
  /** The finished file is there */
  sealed: boolean;
  /** Empty for most drafts */
  timezone: string;
  expires_at: string | null;
  created_at: string;
  form: { roles: { id: string; name: string }[] } | null;
  signers: SignerDetail[];
}

export interface JournalEvent {
  seq: number;
  type: string;
  at: string;
  signer_id: string | null;
  actor: { kind?: string; name?: string; email?: string } | null;
  ip: string;
  data: {
    reason?: string;
    email?: string;
    old?: { name: string; email: string };
    new?: { name: string; email: string };
  } | null;
}

export interface Journal {
  /** The oldest first */
  items: JournalEvent[];
  chain: { ok: boolean; broken_at: number };
}

export async function fetchDetail(id: string): Promise<{ doc: DocumentDetail; journal: Journal }> {
  const address = `/documents/${encodeURIComponent(id)}`;
  const [doc, journal] = await Promise.all([apiGet<DocumentDetail>(address), apiGet<Journal>(`${address}/events`)]);
  return { doc: doc.data, journal: journal.data };
}

/** The document as the list knows it, for the line, the colour and the actions of a row. */
export function toItem(doc: DocumentDetail, journal: Journal, email: string): DocumentItem {
  const last = journal.items.at(-1);
  return {
    id: doc.id,
    title: doc.title,
    status: doc.status,
    expires_at: doc.expires_at,
    created_at: doc.created_at,
    last_event: last ? { type: last.type, at: last.at } : null,
    signers: doc.signers.map(({ id, name, state, email: own }) => ({
      id,
      name,
      state,
      // As the server compares them for the list
      is_me: !!email && own.toLowerCase() === email.toLowerCase()
    }))
  };
}

/** What stands beside the main action. */
export function sideActions(doc: Pick<DocumentDetail, "status" | "sealed">, canWrite: boolean) {
  return {
    // Whoever has a link can sign, so only a writer gets one. A signer by link takes the file there, too.
    links: canWrite && (doc.status === "sent" || doc.status === "completed"),
    verify: doc.sealed,
    void: canWrite && doc.status === "sent"
  };
}

/** Signers whose link is worth passing on. */
export function linkSigners(doc: DocumentDetail): SignerDetail[] {
  return doc.status === "completed" ? doc.signers : doc.signers.filter((s) => s.state !== "signed");
}

// The server: 5 minutes between two emails to one signer, see internal/signing/sender.go
const REMIND_PAUSE_MS = 5 * 60_000;
const ASKING = ["signer.invited", "signer.changed", "signer.reminded"];

/** When the server takes the next reminder, null if it takes one now. */
export function nextReminder(doc: DocumentDetail, journal: Journal, now: number): Date | null {
  const inTurn = new Set(
    doc.signers
      .filter((s) => s.delivery === "email" && s.email && (s.state === "invited" || s.state === "opened"))
      .map((s) => s.id)
  );
  const asked = journal.items
    .filter((e) => e.signer_id && inTurn.has(e.signer_id) && ASKING.includes(e.type))
    .map((e) => Date.parse(e.at) + REMIND_PAUSE_MS);
  const next = Math.max(0, ...asked);
  return doc.status === "sent" && next > now ? new Date(next) : null;
}

/** Date and time in the zone of the document. The zone of the browser if it has none, or one unknown here. */
export function zoned(locale: string, zone: string): { format: (value: string | Date) => string; zone: string } {
  const options = { day: "numeric", month: "short", year: "numeric", hour: "numeric", minute: "2-digit" } as const;
  let format: Intl.DateTimeFormat;
  try {
    format = new Intl.DateTimeFormat(locale, { ...options, timeZone: zone || undefined });
  } catch {
    format = new Intl.DateTimeFormat(locale, options);
  }
  return { format: (value) => format.format(new Date(value)), zone: format.resolvedOptions().timeZone };
}
