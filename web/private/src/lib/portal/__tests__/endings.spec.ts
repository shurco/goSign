import { describe, expect, it } from "vitest";
import { endingOf, REACTIONS } from "../endings";
import type { SignData } from "../types";

const data = (state: SignData["state"], mine: SignData["me"]["state"]): SignData => ({
  state,
  title: "Agreement",
  sender: { organization: "Studio" },
  me: { state: mine }
});

const TABLE = [
  ["not_found", "closed", "not_found"],
  ["not_your_turn", "closed", "not_your_turn"],
  ["already_signed", "closed", "signed"],
  ["completed", "closed", "completed"],
  ["declined", "closed", "declined"],
  ["expired", "closed", "expired"],
  ["voided", "closed", "voided"],
  ["fields_invalid", "field"],
  ["consent_required", "consent"],
  ["name_required", "reload"],
  ["already_identified", "reload"],
  ["too_soon", "message"],
  ["file_not_ready", "message"],
  ["seal_failed", "message"],
  ["email_not_configured", "message"],
  ["rate_limited", "message"]
];

describe("error codes of a signer", () => {
  it.each(TABLE)("%s leads to %s", (code, kind, ending) => {
    expect(REACTIONS[code]).toEqual(ending ? { kind, ending } : { kind });
  });

  it("has a row for every code", () => {
    expect(Object.keys(REACTIONS).sort()).toEqual(TABLE.map(([code]) => code).sort());
  });
});

it.each([
  ["sent", "waiting", "not_your_turn"],
  ["sent", "opened", null],
  ["sent", "signed", "signed"],
  ["completed", "signed", "signed"],
  ["declined", "declined", "declined_mine"],
  ["declined", "invited", "declined"],
  ["voided", "opened", "voided"],
  ["expired", "waiting", "expired"]
] as const)("a document %s of a signer %s ends with %s", (state, mine, ending) => {
  expect(endingOf(data(state, mine))).toBe(ending);
});
