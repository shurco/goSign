import { afterEach, describe, expect, it } from "vitest";
import { SUPPORTED_LOCALES, setLocale, t } from "@/i18n/index.svelte";
// Every type of the journal is written in the server, the list is read from there
import service from "../../../../../../../internal/signing/service.go?raw";
import type { JournalEvent } from "../detail";
import { EVENT_TYPES, eventDetails, eventTitle, sealReason } from "../event-text";

const event = (type: string, over: Partial<JournalEvent> = {}): JournalEvent => ({
  seq: 1,
  type,
  at: "2026-12-20T10:00:00Z",
  signer_id: null,
  actor: null,
  ip: "",
  data: null,
  ...over
});

afterEach(() => setLocale("en"));

it("knows every type of the server", () => {
  const types = [...service.matchAll(/\bEvent\w+\s*=\s*"([a-z_]+\.[a-z_]+)"/g)].map(([, type]) => type);

  expect(EVENT_TYPES.toSorted()).toEqual(types.toSorted());
});

describe.each(Object.keys(SUPPORTED_LOCALES))("%s", (locale) => {
  it("has words for every type", () => {
    setLocale(locale as keyof typeof SUPPORTED_LOCALES);

    for (const type of EVENT_TYPES) {
      const title = eventTitle(event(type), []);
      expect(title, type).not.toContain("history.");
      expect(title, type).not.toContain("{");
    }
  });
});

it("shows a type that it does not know, and does not break", () => {
  expect(eventTitle(event("signer.teleported"), [])).toBe("Event: signer.teleported");
  expect(eventDetails(event("signer.teleported"))).toEqual([]);
});

it("keeps the name that a signer had then", () => {
  const signers = [{ id: "s1", name: "Eve" }] as Parameters<typeof eventTitle>[1];
  const own = event("signer.signed", { signer_id: "s1", actor: { kind: "signer", name: "Ann" } });
  const sender = event("signer.reminded", { signer_id: "s1", actor: { kind: "user", name: "Boss" } });

  expect(eventTitle(own, signers)).toBe("Ann: signed");
  expect(eventTitle(sender, signers)).toBe("Eve: reminder sent");
  expect(eventDetails(sender)).toEqual(["By: Boss"]);
});

it("tells why, who and from where", () => {
  const voided = event("document.voided", {
    data: { reason: "wrong sum" },
    actor: { kind: "api_key" },
    ip: "192.0.2.7"
  });
  const changed = event("signer.changed", {
    data: { old: { name: "Ann", email: "a@example.test" }, new: { name: "Eve", email: "e@example.test" } }
  });

  expect(eventDetails(voided)).toEqual(["Reason: wrong sum", "Through the API", "IP 192.0.2.7"]);
  expect(eventDetails(changed)).toEqual(["Before: Ann, a@example.test. Now: Eve, e@example.test."]);
  expect(eventTitle(changed, [])).toBe("Eve: details changed");
});

it("translates the code of a file that could not be made, also an unknown one", () => {
  expect(sealReason("too_large")).toBe(t("history.sealReason.too_large"));
  expect(sealReason("something_new")).toBe(t("history.sealReason.failed"));
});

it("does not call a mail taken by the server a delivery", () => {
  expect(eventTitle(event("signer.notified"), [])).not.toMatch(/deliver/i);
});

it("names the invited signer, not the one whose signature passed the turn on", () => {
  const signers = [{ id: "s2", name: "Eve" }] as Parameters<typeof eventTitle>[1];
  const invited = event("signer.invited", { signer_id: "s2", actor: { kind: "signer", name: "Ann" } });

  expect(eventTitle(invited, signers)).toBe("Eve: their turn now");
});
