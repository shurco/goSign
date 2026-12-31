// Which screen ends the way of the signer, and what each error code of a signer route leads to.
import type { SignData } from "./types";

export type Ending =
  "not_your_turn" | "expired" | "voided" | "declined" | "declined_mine" | "signed" | "completed" | "not_found";

export type Reaction =
  /** The document is closed for this signer: the page asks for it again and shows why */
  | { kind: "closed"; ending: Ending }
  /** The first wrong field */
  | { kind: "field" }
  /** The consent text has changed: the new one, unticked */
  | { kind: "consent" }
  /** The page asks again, the step of the name shows itself if it is needed */
  | { kind: "reload" }
  /** The words of the code, the signer stays where they are */
  | { kind: "message" };

const closed = (ending: Ending): Reaction => ({ kind: "closed", ending });

export const REACTIONS: Record<string, Reaction> = {
  not_found: closed("not_found"),
  not_your_turn: closed("not_your_turn"),
  already_signed: closed("signed"),
  completed: closed("completed"),
  declined: closed("declined"),
  expired: closed("expired"),
  voided: closed("voided"),
  fields_invalid: { kind: "field" },
  consent_required: { kind: "consent" },
  name_required: { kind: "reload" },
  already_identified: { kind: "reload" },
  too_soon: { kind: "message" },
  file_not_ready: { kind: "message" },
  seal_failed: { kind: "message" },
  email_not_configured: { kind: "message" },
  rate_limited: { kind: "message" }
};

/** Null while the signer has something to do. */
export function endingOf({ state, me }: SignData): Ending | null {
  if (me.state === "declined") {
    return "declined_mine";
  }
  if (state === "declined" || state === "voided" || state === "expired") {
    return state;
  }
  if (me.state === "signed") {
    return "signed";
  }
  if (state === "completed") {
    return "completed";
  }
  return me.state === "waiting" ? "not_your_turn" : null;
}
