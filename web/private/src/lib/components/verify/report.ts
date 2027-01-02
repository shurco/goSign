/** What the page reads of the answers of the verification (see pkg/pdf/verify), and what it says about them. */

import type { Tone } from "@/ui/Band.svelte";
import type { InkStep } from "@/ui/ink";

export type FileStatus = "unsigned" | "modified" | "revoked" | "unverified" | "untrusted" | "unconfirmed" | "valid";

type Check = "passed" | "failed" | "unknown";

export interface FileSignature {
  integrity: Check; // unless passed, what the file says about the signer is not checked
  coverage: Check;
  trust: Check;
  revocation: Check;
  level: string; // B-B, B-T, timestamp for a time stamp of the document, or empty
  issued_here: boolean;
  name: string; // the /Name of the signature, else the person of the certificate
  name_in_certificate: boolean; // else name is only what whoever signed wrote
  signer: string; // the holder of the certificate
  organization: string;
  country: string;
  serial_number: string; // of the certificate
  issuer: string;
  signed_at: string | null; // what the signer claims
  timestamp_at: string | null; // what a trusted time service confirms
  expired_at: string | null; // since when trust fails only because a certificate expired, without a time stamp
  added_to_page: number; // the page on which a later signature shows something, or 0
}

export interface FileReport {
  status: FileStatus;
  sha256: string;
  signatures: FileSignature[];
  revocation_check_off?: boolean; // the server asks no issuer about revocation
  no_trust_list?: boolean; // the server has no trust list and gets none: issuers were not looked up
  document: VerifiedDocument | null; // whose finished file it is, if it is one of this server
}

export interface VerifiedDocument {
  status: "sent" | "completed" | "declined" | "expired" | "voided";
  completed_at: string | null;
  sha256: string; // of the finished file, empty while it is made
}

/** What the title says: the status of the server, or why a file is untrusted. */
export type Verdict = FileStatus | "ownSeal" | "expired";

export function verdict({ status, signatures }: FileReport): Verdict {
  if (status !== "untrusted") {
    return status;
  }
  // Only if it explains every signature that no authority vouches for
  const explains = (reason: (s: FileSignature) => unknown) =>
    signatures.some(reason) && signatures.every((s) => s.trust === "passed" || reason(s));
  // The authority of an expired one is known, so "unknown issuer" would be wrong
  if (explains((s) => s.expired_at)) {
    return "expired";
  }
  return explains((s) => s.issued_here) ? "ownSeal" : "untrusted";
}

/** A later signature shows something that the one before did not see. */
export const addedLater = (report: FileReport): boolean => report.signatures.some((s) => s.added_to_page);

const TONES: Record<FileStatus, Tone> = {
  valid: "mint",
  modified: "red",
  revoked: "red",
  unverified: "yellow",
  untrusted: "yellow",
  unconfirmed: "yellow",
  unsigned: "lilac"
};

export function tone(report: FileReport): Tone {
  return report.status === "valid" && addedLater(report) ? "yellow" : TONES[report.status];
}

/** Who holds the certificate. The name that the signer wrote comes second: anybody can write anything. */
const holder = (s: FileSignature): string => s.signer || s.name || "—";

// As the server decides it, see Signature.status in pkg/pdf/verify
const broken = (s: FileSignature): boolean =>
  s.integrity === "failed" || s.coverage === "failed" || (s.integrity === "passed" && s.coverage !== "passed");

export interface CheckRow {
  /** Under verify.rows, its explanation has the suffix "Hint" */
  key: string;
  mark: Check;
  name?: string;
  /** A moment to name in the explanation */
  at?: string;
}

function contentRow(report: FileReport): CheckRow {
  if (report.signatures.length === 0 || report.signatures.some(broken)) {
    return { key: "content.failed", mark: "failed" };
  }
  if (report.signatures.some((s) => s.integrity !== "passed")) {
    return { key: "content.unknown", mark: "unknown" };
  }
  if (addedLater(report)) {
    return { key: "content.added", mark: "unknown" };
  }
  return { key: "content.passed", mark: "passed" };
}

const issuers = (signatures: FileSignature[]): string =>
  [...new Set(signatures.map((s) => s.issuer || "—"))].join(", ");

function issuerRow(signatures: FileSignature[]): CheckRow {
  const checked = signatures.filter((s) => s.integrity === "passed");
  const untrusted = checked.filter((s) => s.trust === "failed" && !s.expired_at);
  if (untrusted.length) {
    return { key: "issuer.failed", mark: "failed", name: issuers(untrusted) };
  }
  if (checked.length < signatures.length || checked.some((s) => s.trust === "unknown")) {
    return { key: "issuer.unknown", mark: "unknown" };
  }
  return { key: "issuer.passed", mark: "passed", name: issuers(checked) };
}

function certificateRow(signatures: FileSignature[]): CheckRow {
  const revoked = signatures.find((s) => s.integrity === "passed" && s.revocation === "failed");
  if (revoked) {
    return { key: "certificate.revoked", mark: "failed", name: holder(revoked) };
  }
  const expired = signatures.find((s) => s.expired_at);
  if (expired) {
    return { key: "certificate.expired", mark: "failed", name: holder(expired), at: expired.expired_at! };
  }
  const unknown = signatures.find((s) => s.integrity !== "passed" || s.revocation !== "passed");
  if (unknown) {
    return { key: "certificate.unknown", mark: "unknown", name: holder(unknown) };
  }
  return { key: "certificate.passed", mark: "passed" };
}

function timeRow(signatures: FileSignature[]): CheckRow {
  // A time stamp of the document is not somebody who signed
  const signers = signatures.filter((s) => s.level !== "timestamp");
  const people = signers.length ? signers : signatures;
  const unproved = people.find((s) => !s.timestamp_at || s.integrity !== "passed");
  if (!unproved) {
    const latest = people
      .map((s) => s.timestamp_at!)
      .sort()
      .at(-1);
    return { key: "time.passed", mark: "passed", at: latest };
  }
  return unproved.signed_at
    ? { key: "time.claimed", mark: "unknown", at: unproved.signed_at }
    : { key: "time.none", mark: "unknown" };
}

/** Content, issuer, expiry and revocation, time: each takes the worst of the signatures. */
export function checkRows(report: FileReport): CheckRow[] {
  const { status, signatures } = report;
  if (status === "unsigned") {
    return [];
  }
  if (signatures.length === 0) {
    return status === "modified" ? [contentRow(report)] : [];
  }
  return [contentRow(report), issuerRow(signatures), certificateRow(signatures), timeRow(signatures)];
}

function inkState(status: FileStatus, s: FileSignature): InkStep["state"] {
  if (broken(s) || (s.integrity === "passed" && s.revocation === "failed")) {
    return "declined"; // the line is cut
  }
  const unchecked = s.integrity !== "passed" || (status === "unconfirmed" && s.revocation !== "passed");
  return unchecked ? "waiting" : "done";
}

/** The line under the title. It is a decoration: the words around it say the same. */
export function inkSteps({ status, signatures }: FileReport): InkStep[] {
  if (status === "unsigned" || signatures.length === 0) {
    const state = status === "modified" ? "declined" : "waiting";
    return [
      { label: "", state },
      { label: "", state }
    ];
  }
  return signatures.map((s) => ({ label: holder(s), state: inkState(status, s) }));
}
