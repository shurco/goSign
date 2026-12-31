import { expect, it } from "vitest";
import { linkSigners, nextReminder, toItem, zoned, type DocumentDetail, type Journal } from "../detail";

const signer = (id: string, over: object = {}) => ({
  id,
  role_id: id,
  name: id,
  email: `${id}@example.test`,
  delivery: "email",
  state: "invited",
  ...over
});

const doc = (status: string, signers: object[]) => ({ id: "d1", status, signers }) as unknown as DocumentDetail;

const journal = (...items: [string, string, string][]) =>
  ({
    items: items.map(([type, signer_id, at], seq) => ({ seq, type, signer_id, at }))
  }) as unknown as Journal;

const at = (minute: number) => `2026-12-20T10:${String(minute).padStart(2, "0")}:00Z`;

it("knows the user by the address, whatever its case", () => {
  const item = toItem(
    doc("sent", [signer("ann"), signer("bob", { email: "" })]),
    journal(["signer.opened", "ann", at(1)]),
    "Ann@Example.test"
  );

  expect(item.signers.map((s) => s.is_me)).toEqual([true, false]);
  expect(item.last_event).toEqual({ type: "signer.opened", at: at(1) });
  expect(toItem(doc("sent", [signer("bob", { email: "" })]), journal(), "").signers[0].is_me).toBe(false);
});

it("waits 5 minutes after the last email to a signer in turn", () => {
  const sent = doc("sent", [signer("ann"), signer("bob", { state: "waiting" }), signer("eve", { delivery: "link" })]);
  const events = journal(
    ["signer.invited", "ann", at(0)],
    ["signer.reminded", "ann", at(10)],
    ["signer.changed", "bob", at(30)],
    ["signer.invited", "eve", at(30)]
  );

  expect(nextReminder(sent, events, Date.parse(at(12)))).toEqual(new Date(at(15)));
  expect(nextReminder(sent, events, Date.parse(at(15)))).toBeNull();
  expect(nextReminder(doc("voided", [signer("ann")]), events, Date.parse(at(12)))).toBeNull();
});

it("gives the links of those who have not signed, and of everybody for the finished file", () => {
  const signers = [signer("ann", { state: "signed" }), signer("bob")];

  expect(linkSigners(doc("sent", signers)).map((s) => s.id)).toEqual(["bob"]);
  expect(linkSigners(doc("completed", signers)).map((s) => s.id)).toEqual(["ann", "bob"]);
});

it("writes the time in the zone of the document, and in any zone without one", () => {
  expect(zoned("en", "Asia/Tokyo").format(at(0))).toContain("7:00");
  expect(zoned("en", "Asia/Tokyo").zone).toBe("Asia/Tokyo");
  expect(zoned("en", "Mars/Olympus").zone).toBe(zoned("en", "").zone);
});
