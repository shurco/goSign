// What a line of the journal says, in the language of the user.

import { t, te } from "@/i18n/index.svelte";
import type { JournalEvent, SignerDetail } from "./detail";

// Every type of internal/signing/service.go. A written table: the check of the dictionaries reads it.
const TITLES: Record<string, string> = {
  "document.created": "history.event.created",
  "document.sent": "history.event.sent",
  "document.completed": "history.event.completed",
  "document.declined": "history.event.declined",
  "document.expired": "history.event.expired",
  "document.voided": "history.event.voided",
  "document.sealed": "history.event.sealed",
  "document.seal_failed": "history.event.sealFailed",
  "signer.opened": "history.event.signerOpened",
  "signer.signed": "history.event.signerSigned",
  "signer.declined": "history.event.signerDeclined",
  "signer.invited": "history.event.invited",
  "signer.notified": "history.event.notified",
  "signer.reminded": "history.event.reminded",
  "signer.changed": "history.event.changed",
  "signer.link_issued": "history.event.linkIssued",
  "document.deadline_changed": "reminders.deadlineChanged"
};

export const EVENT_TYPES = Object.keys(TITLES);

/** Why there is no finished file. The journal has a code, see internal/sealing/job.go. */
export function sealReason(code: string): string {
  const key = `history.sealReason.${code}`;
  return t(te(key) ? key : "history.sealReason.failed");
}

export function eventTitle(event: JournalEvent, signers: SignerDetail[]): string {
  const signer = signers.find((s) => s.id === event.signer_id);
  // What a signer did keeps the name of then; the place may belong to another person now.
  // An invitation is not what its actor did to themselves: the signer before has passed the turn on.
  const self = event.actor?.kind === "signer" && event.type !== "signer.invited";
  const own = self ? event.actor!.name : (event.data?.new?.name ?? signer?.name);
  const name = own?.trim() || signer?.email || t("history.signer");
  return TITLES[event.type] ? t(TITLES[event.type], { name }) : t("history.event.unknown", { type: event.type });
}

const person = (contact: { name?: string; email?: string }): string =>
  [contact.name, contact.email].filter(Boolean).join(", ");

export function eventDetails(event: JournalEvent): string[] {
  const { data, actor } = event;
  const lines: string[] = [];
  if (data?.reason) {
    const reason = event.type === "document.seal_failed" ? sealReason(data.reason) : data.reason;
    lines.push(t("docs.feed.reason", { reason }));
  }
  if (data?.old && data.new) {
    lines.push(t("history.changedFrom", { before: person(data.old), after: person(data.new) }));
  }
  if (data?.email) {
    lines.push(data.email);
  }
  // Who of the organization did it
  if (actor?.kind === "api_key") {
    lines.push(t("history.byApi"));
  } else if (actor?.kind === "user") {
    lines.push(t("history.by", { name: actor.name?.trim() || actor.email || "" }));
  }
  if (event.ip) {
    lines.push(`IP ${event.ip}`);
  }
  return lines;
}
