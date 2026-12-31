// What GET /v1/sign/:token answers. Before the turn of the signer most of it is missing.
import type { Form } from "@/editor/form";
import type { Answers } from "@/editor/rules";

export interface Me {
  state: "waiting" | "invited" | "opened" | "signed" | "declined";
  id?: string;
  role_id?: string;
  name?: string;
  email?: string;
  signed_at?: string;
  declined_at?: string;
}

export interface SignerMark {
  name?: string;
  state: Me["state"];
  me?: boolean;
}

export interface PageImage {
  /** The id of the page in the form */
  id: string;
  width: number;
  height: number;
  preview_url: string;
}

export interface ConsentOffer {
  version: string;
  locale?: string;
  text?: string;
  texts: Record<string, string>;
}

export interface SignData {
  /** The server can send emails, so the finished PDF can go to the signer */
  mail_ready?: boolean;
  state: "draft" | "sent" | "completed" | "declined" | "expired" | "voided";
  title: string;
  sender: { name?: string; organization: string };
  me: Me;
  message?: string;
  locale?: string;
  expires_at?: string;
  timezone?: string;
  signers?: SignerMark[];
  form?: Form;
  /** Accepted answers of the signers before */
  answers?: Answers;
  draft?: Answers;
  pages?: PageImage[];
  consent?: ConsentOffer;
}
