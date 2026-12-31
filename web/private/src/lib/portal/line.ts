// The line of ink of the signers: who has signed, who is now, who waits.
import type { InkStep } from "@/ui/ink";
import type { SignerMark } from "./types";

const STATES: Record<SignerMark["state"], InkStep["state"]> = {
  waiting: "waiting",
  invited: "next",
  opened: "next",
  signed: "done",
  declined: "declined"
};

/** `myPath` is the drawn signature of this signer, which takes the place of the loops. */
export function signerLine(signers: SignerMark[], you: string, myPath?: string): InkStep[] {
  return signers.map((signer) => ({
    label: signer.me ? you : (signer.name ?? ""),
    state: STATES[signer.state],
    path: signer.me ? myPath : undefined
  }));
}
