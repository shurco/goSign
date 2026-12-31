import { describe, expect, it } from "vitest";
import type { DocumentItem, DocumentSigner } from "@/components/documents/documents";
import { documentAction, documentTone, unopenedDays } from "../status";

const NOW = Date.parse("2026-12-20T12:00:00Z");
const signer = (state: DocumentSigner["state"], isMe: boolean): DocumentSigner => ({
  id: state,
  name: "Ann",
  state,
  is_me: isMe
});

function document(
  status: DocumentItem["status"],
  signers: DocumentSigner[],
  at = "2026-12-20T10:00:00Z"
): DocumentItem {
  return {
    id: "d1",
    title: "Contract",
    status,
    expires_at: null,
    created_at: at,
    last_event: { type: "signer.invited", at },
    signers
  };
}

// The six states, each when the user is the signer who is asked and when somebody else is
describe.each([
  ["draft", "plain", "send", "plain", "send"],
  ["sent", "red", "sign", "lilac", "remind"],
  ["completed", "mint", "download", "mint", "download"],
  ["declined", "ink", "repeat", "ink", "repeat"],
  ["expired", "ink", "repeat", "ink", "repeat"],
  ["voided", "ink", "repeat", "ink", "repeat"]
] as const)("%s", (status, myTone, myAction, otherTone, otherAction) => {
  it.each([
    ["mine", true, myTone, myAction],
    ["of somebody else", false, otherTone, otherAction]
  ] as const)("has a colour and an action when it is %s", (_case, isMe, tone, action) => {
    const doc = document(status, [signer("invited", isMe)]);

    expect(documentTone(doc, NOW)).toBe(tone);
    expect(documentAction(doc, true)).toBe(action);
    // A viewer can only take the finished file
    expect(documentAction(doc, false)).toBe(status === "completed" ? "download" : null);
  });
});

describe("unopenedDays", () => {
  const old = "2026-12-17T11:00:00Z";

  it("counts from the third day and turns the colour yellow", () => {
    const doc = document("sent", [signer("invited", false)], old);

    expect(unopenedDays(doc, NOW)).toBe(3);
    expect(documentTone(doc, NOW)).toBe("yellow");
  });

  it.each([
    ["it is younger", document("sent", [signer("invited", false)], "2026-12-18T12:00:00Z")],
    ["it was opened", document("sent", [signer("opened", false)], old)],
    ["it is the turn of the user", document("sent", [signer("invited", true)], old)],
    ["it is not sent", document("draft", [signer("invited", false)], old)]
  ])("is 0 if %s", (_case, doc) => {
    expect(unopenedDays(doc, NOW)).toBe(0);
  });
});
