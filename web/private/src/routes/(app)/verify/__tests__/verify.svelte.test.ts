import { describe, expect, it, vi } from "vitest";
import { d, t } from "@/i18n/index.svelte";
import { check, sent, signature, text, useScreen } from "./screen";
import type { FileStatus } from "@/components/verify/report";

const state = vi.hoisted(() => ({ page: { url: new URL("http://localhost/verify") } }));
vi.mock("$app/state", () => state);

const title = () => document.querySelector("h1")!.textContent;
const tone = () => document.querySelector<HTMLElement>(".band")!.dataset.tone;
const STATUSES: FileStatus[] = ["unsigned", "modified", "revoked", "unverified", "untrusted", "unconfirmed", "valid"];

useScreen();

describe("a file", () => {
  it.each(STATUSES)("says that it is %s", async (status) => {
    await check(status);

    expect(sent).toEqual(["/v1/verify/pdf"]);
    expect(text()).toContain(t(`verify.status.${status}`));
    expect(text()).toContain(t(`verify.status.${status}Hint`));
  });

  it("lists the signatures with the claimed time", async () => {
    await check("valid", [signature]);

    for (const part of ["Acme Ltd", "Test authority", "B-T", t("verify.claimedTime")]) {
      expect(text()).toContain(part);
    }
    expect(text()).not.toContain(t("verify.trustedTime"));
  });

  it("shows who signed, next to the holder of the certificate", async () => {
    await check("valid", [
      { ...signature, name: "Jan Testowy", organization: "Test ministry", country: "PL", serial_number: "0AF3" }
    ]);

    expect(document.querySelector(".signers li")!.textContent).toMatch(/^\s*Jan Testowy/);
    for (const part of ["Acme Ltd", "Test ministry", "PL", "0AF3"]) {
      expect(text()).toContain(part);
    }
    for (const key of ["holder", "organization", "country", "serialNumber"]) {
      expect(text()).toContain(t(`verify.${key}`));
    }
  });

  it.each(["", "Acme Ltd"])("names the holder of the certificate once, /Name %o", async (name) => {
    await check("valid", [{ ...signature, name }]);

    expect(text().split("Acme Ltd")).toHaveLength(2);
    for (const key of ["holder", "organization", "country", "serialNumber"]) {
      expect(text()).not.toContain(t(`verify.${key}`));
    }
  });

  it.each([
    ["passed", false],
    ["failed", true],
    ["unknown", true]
  ] as const)("says that the data is not checked: integrity %s, %s", async (integrity, told) => {
    await check("valid", [{ ...signature, integrity, name: "Jan Testowy" }]);

    expect(text().includes(t("verify.notChecked"))).toBe(told);
  });

  it.each([
    ["passed", false, true],
    ["passed", true, false],
    ["unknown", false, false]
  ] as const)("says who wrote the name: integrity %s, in the certificate %s, %s", async (integrity, known, told) => {
    await check("valid", [{ ...signature, integrity, name: "The President", name_in_certificate: known }]);

    expect(text().includes(t("verify.ownName"))).toBe(told);
  });

  it.each(["Acme Ltd", ""])("keeps the holder line beside a written name, holder %o", async (signer) => {
    await check("valid", [{ ...signature, signer, name: "Acme Ltd", name_in_certificate: false }]);

    expect(text()).toContain(t("verify.holder"));
  });

  it("warns that a signature could not be checked", async () => {
    await check("unverified", [{ ...signature, integrity: "unknown", trust: "unknown", level: "" }]);

    expect(tone()).toBe("yellow");
  });

  it("shows the time of the time service if there is one", async () => {
    await check("valid", [{ ...signature, timestamp_at: "2026-12-30T10:00:05Z" }]);

    expect(text()).toContain(t("verify.trustedTime"));
    expect(text()).not.toContain(t("verify.claimedTime"));
  });

  it("explains a certificate that has expired since", async () => {
    const at = "2026-06-01T12:00:00Z";
    await check("untrusted", [{ ...signature, trust: "failed", expired_at: at }]);

    expect(text()).toContain(t("verify.expired", { date: d(at, "long") }));
    expect(tone()).toBe("yellow");
  });

  const expired = { ...signature, trust: "failed", expired_at: "2026-06-01T12:00:00Z" } as const;
  const stranger = { ...signature, trust: "failed" } as const;

  it.each([
    ["one expired", [expired], "expired"],
    ["an expired one next to a trusted one", [signature, expired], "expired"],
    ["an expired seal of this server", [{ ...expired, issued_here: true }], "expired"],
    ["an expired one next to a stranger", [expired, stranger], "untrusted"]
  ] as const)("says in the title why it is not trusted: %s", async (_, signatures, key) => {
    await check("untrusted", [...signatures]);

    expect(title()).toBe(t(`verify.status.${key}`));
    expect(text()).toContain(t(`verify.status.${key}Hint`));
    expect(tone()).toBe("yellow");
  });

  it("keeps the title of a worse status", async () => {
    await check("modified", [expired]);

    expect(title()).toBe(t("verify.status.modified"));
  });

  it("says nothing about expiry without it", async () => {
    await check("untrusted", [{ ...signature, trust: "failed" }]);

    expect(text()).not.toContain("expired");
  });

  it("warns about a signature that draws on a page", async () => {
    await check("valid", [signature, { ...signature, added_to_page: 2 }]);

    expect(text().split(t("verify.addedToPage", { page: 2 }))).toHaveLength(2);
    expect(text()).toContain(t("verify.addedLater"));
    expect(tone()).toBe("yellow");
  });

  it("keeps a file without such a signature green", async () => {
    await check("valid", [signature]);

    expect(tone()).toBe("mint");
    expect(text()).not.toContain(t("verify.addedLater"));
  });

  it.each([
    ["valid", null, true],
    ["untrusted", null, true],
    ["untrusted", { status: "completed" }, false],
    ["modified", null, false],
    ["unsigned", null, false],
    ["unverified", null, false]
  ] as const)("tells about other programs: %s, document %o, %s", async (status, own, told) => {
    await check(status, [], own);

    expect(text().includes(t("verify.otherPrograms"))).toBe(told);
  });

  it("explains the seal of this server", async () => {
    await check("untrusted", [{ ...signature, trust: "failed", issued_here: true }]);

    expect(title()).toBe(t("verify.status.ownSeal"));
    expect(text()).toContain(t("verify.status.ownSealHint"));
  });

  it.each([true, false])("says whose name a seal of this server carries: issued here %s", async (issued_here) => {
    await check("untrusted", [{ ...signature, trust: "failed", issued_here }]);

    expect(text().includes("not the signature of a person")).toBe(issued_here);
  });

  it("does not call the time of a signature what a signer claims", async () => {
    await check("valid", [signature]);

    expect(text()).not.toMatch(/claimed by the signer/i);
  });

  it("does not vouch for a stranger next to the seal of this server", async () => {
    await check("untrusted", [
      { ...signature, trust: "failed", issued_here: true },
      { ...signature, trust: "failed" }
    ]);

    expect(title()).toBe(t("verify.status.untrusted"));
  });
});
