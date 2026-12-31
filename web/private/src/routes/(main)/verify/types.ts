/** What the page reads of the answers of the verification, see pkg/pdf/verify. */

export type FileStatus = "unsigned" | "modified" | "revoked" | "unverified" | "untrusted" | "unconfirmed" | "valid";

export interface FileSignature {
  integrity: "passed" | "failed" | "unknown"; // unless passed, what the file says about the signer is not checked
  trust: "passed" | "failed" | "unknown";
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
  signatures: FileSignature[];
  document: VerifiedDocument | null; // whose finished file it is, if it is one of this server
}

export interface VerifiedDocument {
  status: "sent" | "completed" | "declined" | "expired" | "voided";
  completed_at: string | null;
  sha256: string; // of the finished file, empty while it is made
}
