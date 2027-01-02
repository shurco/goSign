import { describe, expect, it, vi } from "vitest";
import { SUPPORTED_LOCALES, messages, t } from "@/i18n/index.svelte";
import { answers, check, json, open, sent, settle, signature, text, upload, useScreen } from "./screen";
import type { FileStatus } from "@/components/verify/report";

const state = vi.hoisted(() => ({ page: { url: new URL("http://localhost/verify") } }));
vi.mock("$app/state", () => state);

const STATUSES: FileStatus[] = ["unsigned", "modified", "revoked", "unverified", "untrusted", "unconfirmed", "valid"];
const DOCUMENT_STATES = ["sent", "completed", "declined", "expired", "voided"];

useScreen();

it.each(Object.keys(SUPPORTED_LOCALES))("has the texts of every status in %s", (locale) => {
  const verify = messages[locale].verify as Record<string, Record<string, string>>;
  for (const status of [...STATUSES, "expired", "ownSeal"]) {
    expect(verify.status[status], status).toBeTruthy();
    expect(verify.status[`${status}Hint`], status).toBeTruthy();
  }
  for (const state of DOCUMENT_STATES) {
    expect(verify.state[state], state).toBeTruthy();
  }
  for (const key of ["holder", "organization", "country", "serialNumber", "notChecked", "ownName", "uploadOwn"]) {
    expect(verify[key], key).toBeTruthy();
  }
  expect(verify.addedToPage).toContain("{page}");
  expect(verify.expired).toContain("{date}");
  for (const status of ["revoked", "unconfirmed", "unverified"]) {
    expect(verify.advice[status], status).toBeTruthy();
  }
  expect(verify.addedLater).toBeTruthy();
  expect(verify.otherPrograms).toBeTruthy();
});

it("calls nothing but a valid file genuine", () => {
  const { status } = messages.ru.verify as { status: Record<string, string> };
  const genuine = Object.keys(status).filter((key) => status[key].toLowerCase().includes("настоящ"));

  expect(genuine).toEqual(["valid"]);
});

it.each([
  [422, "pdf_damaged", "verify.damaged"],
  [413, "pdf_too_large", "verify.tooLarge"],
  [500, "internal", "verify.failed"]
])("explains the refusal %i %s", async (status, code, key) => {
  answers(() => json({ message: "x", code }, status));
  await open();
  await upload();

  expect(document.querySelector('[role="alert"]')?.textContent).toContain(t(key));
});

it("checks the same file again if revocation could not be asked", async () => {
  await check("unconfirmed", [{ ...signature, revocation: "unknown" }]);

  const again = [...document.querySelectorAll("button")].find((b) => b.textContent?.trim() === t("verify.again"))!;
  again.click();
  await settle();

  expect(sent).toEqual(["/v1/verify/pdf", "/v1/verify/pdf"]);
});

it("names the file that it has checked", async () => {
  await check("valid", [signature]);

  expect(document.querySelector('[role="status"]')!.textContent).toContain("a.pdf");
  expect(text()).toContain(t("verify.notStored"));
});

it("says when to try again if the server is busy", async () => {
  answers(
    () =>
      new Response(JSON.stringify({ message: "x", code: "rate_limited" }), {
        status: 429,
        headers: { "Retry-After": "60" }
      })
  );
  await open();
  await upload();

  expect(document.querySelector('[role="alert"]')?.textContent).toContain(t("errors.rateLimited", { minutes: 1 }));
});

describe("the QR code of a document", () => {
  it("shows state, time and hash", async () => {
    answers(() => json({ data: { status: "completed", completed_at: "2026-12-30T10:00:00Z", sha256: "ab12" } }));
    await open("?document=7c1e");

    expect(sent).toEqual(["/v1/verify/documents/7c1e"]);
    expect(text()).toContain(t("verify.state.completed"));
    // The state and the label of the date are the same word: once is enough
    expect(text().split(t("verify.completedAt"))).toHaveLength(2);
    expect(text()).toContain("ab12");
    expect(text()).toContain(t("verify.uploadOwn"));
  });

  it("tells that there is no such document", async () => {
    answers(() => json({ message: "Document not found", code: "not_found" }, 404));
    await open("?document=7c1e");

    expect(document.querySelector('[role="alert"]')?.textContent).toContain(t("verify.documentMissing"));
  });

  it("is not there without the parameter", async () => {
    await open();

    expect(sent).toEqual([]);
    expect(text()).not.toContain(t("verify.document"));
  });
});

it("does not offer to try again where the server asks nobody about revocation", async () => {
  const report = { status: "unconfirmed", sha256: "", signatures: [{ ...signature, revocation: "unknown" }] };
  answers(() => json({ data: { ...report, document: null, revocation_check_off: true } }));
  await open();
  await upload();

  expect(text()).toContain(t("verify.advice.revocationOff"));
  expect(text()).not.toContain(t("verify.again"));
});

it("says that the issuer was not looked up without a trust list", async () => {
  const report = { status: "untrusted", sha256: "", signatures: [{ ...signature, trust: "unknown" }] };
  answers(() => json({ data: { ...report, document: null, no_trust_list: true } }));
  await open();
  await upload();

  expect(text()).toContain(t("verify.advice.noTrustList"));
  expect(text()).toContain(t("verify.rows.issuer.unknown"));
});
