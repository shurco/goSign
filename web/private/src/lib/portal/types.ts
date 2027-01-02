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

/** How the organization of the document shows itself */
export interface Brand {
  name: string;
  /** Of the main button and the line of signatures, with the text on it. Missing for the colours of Firmisto */
  color?: string;
  text_color?: string;
  /** The address of the picture, missing without a logo */
  logo?: string;
}

export interface SignData {
  state: "draft" | "sent" | "completed" | "declined" | "expired" | "voided";
  title: string;
  brand?: Brand;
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
