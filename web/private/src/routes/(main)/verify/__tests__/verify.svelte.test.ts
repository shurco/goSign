import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { SUPPORTED_LOCALES, d, messages, t } from "@/i18n/index.svelte";
import Verify from "../+page.svelte";
import type { FileSignature, FileStatus } from "../types";

const state = vi.hoisted(() => ({ page: { url: new URL("http://localhost/verify") } }));
vi.mock("$app/state", () => state);

const STATUSES: FileStatus[] = ["unsigned", "modified", "revoked", "unverified", "untrusted", "unconfirmed", "valid"];
const DOCUMENT_STATES = ["sent", "completed", "declined", "expired", "voided"];

const signature: FileSignature = {
  integrity: "passed",
  trust: "passed",
  level: "B-T",
  issued_here: false,
  name: "",
  name_in_certificate: true,
  signer: "Acme Ltd",
  organization: "",
  country: "",
  serial_number: "",
  issuer: "Test authority",
  signed_at: "2026-12-30T10:00:00Z",
  timestamp_at: null,
  expired_at: null,
  added_to_page: 0
};

let sent: string[];
let answer: () => Response;
let mounted: ReturnType<typeof mount>;

const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status });
const text = () => document.body.textContent ?? "";

const settle = async (): Promise<void> => {
  await new Promise((resolve) => setTimeout(resolve));
  flushSync();
};

async function open(query = ""): Promise<void> {
  state.page.url = new URL(`http://localhost/verify${query}`);
  mounted = mount(Verify, { target: document.body });
  await settle();
}

async function upload(): Promise<void> {
  const input = document.querySelector<HTMLInputElement>('input[type="file"]')!;
  Object.defineProperty(input, "files", { configurable: true, value: [new File(["%PDF-1.7"], "a.pdf")] });
  input.dispatchEvent(new Event("change", { bubbles: true }));
  await settle();
}

async function check(
  status: FileStatus,
  signatures: FileSignature[] = [],
  document: object | null = null
): Promise<void> {
  answer = () => json({ data: { status, signatures, document } });
  await open();
  await upload();
}

beforeEach(() => {
  sent = [];
  answer = () => json({});
  vi.stubGlobal("fetch", async (url: string) => {
    sent.push(url);
    return answer();
  });
});

afterEach(() => {
  unmount(mounted);
  vi.unstubAllGlobals();
});

it.each(Object.keys(SUPPORTED_LOCALES))("has the texts of every status in %s", (locale) => {
  const verify = messages[locale].verify as Record<string, Record<string, string>>;
  for (const status of STATUSES) {
    expect(verify.status[status], status).toBeTruthy();
    expect(verify.status[`${status}Hint`], status).toBeTruthy();
  }
  for (const state of DOCUMENT_STATES) {
    expect(verify.state[state], state).toBeTruthy();
  }
  for (const key of ["holder", "organization", "country", "serialNumber", "notChecked", "ownName"]) {
    expect(verify[key], key).toBeTruthy();
  }
  expect(verify.addedToPage).toContain("{page}");
  expect(verify.expired).toContain("{date}");
  expect(verify.status.expired).toBeTruthy();
  expect(verify.status.expiredHint).toBeTruthy();
  expect(verify.addedLater).toBeTruthy();
  expect(verify.otherPrograms).toBeTruthy();
});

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

    expect(document.querySelector("li")!.textContent).toMatch(/^\s*Jan Testowy/);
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

    const box = document.querySelector('[role="status"]')!;
    expect(box.className).toContain("yellow");
    expect(box.className).not.toContain("green");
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
    expect(document.querySelector('[role="status"]')!.className).toContain("yellow");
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

    const box = document.querySelector('[role="status"]')!;
    expect(box.querySelector("strong")!.textContent).toBe(t(`verify.status.${key}`));
    expect(box.querySelector("p")!.textContent).toBe(t(`verify.status.${key}Hint`));
    expect(box.className).toContain("yellow");
  });

  it("keeps the title of a worse status", async () => {
    await check("modified", [expired]);

    expect(document.querySelector("strong")!.textContent).toBe(t("verify.status.modified"));
  });

  it("says nothing about expiry without it", async () => {
    await check("untrusted", [{ ...signature, trust: "failed" }]);

    expect(text()).not.toContain("expired");
  });

  it("warns about a signature that draws on a page", async () => {
    await check("valid", [signature, { ...signature, added_to_page: 2 }]);

    expect(text().split(t("verify.addedToPage", { page: 2 }))).toHaveLength(2);
    expect(text()).toContain(t("verify.addedLater"));
    const box = document.querySelector('[role="status"]')!;
    expect(box.className).toContain("yellow");
    expect(box.className).not.toContain("green");
  });

  it("keeps the green box for a file without such a signature", async () => {
    await check("valid", [signature]);

    expect(document.querySelector('[role="status"]')!.className).toContain("green");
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

    expect(text()).toContain(t("verify.issuedHere"));
  });

  it("does not vouch for a stranger next to the seal of this server", async () => {
    await check("untrusted", [
      { ...signature, trust: "failed", issued_here: true },
      { ...signature, trust: "failed" }
    ]);

    expect(text()).not.toContain(t("verify.issuedHere"));
  });

  it.each([
    [422, "pdf_damaged", "verify.damaged"],
    [413, "pdf_too_large", "verify.tooLarge"],
    [500, "internal", "verify.failed"]
  ])("explains the refusal %i %s", async (status, code, key) => {
    answer = () => json({ message: "x", code }, status);
    await open();
    await upload();

    expect(document.querySelector('[role="alert"]')?.textContent).toContain(t(key));
  });
});

it("says when to try again if the server is busy", async () => {
  answer = () =>
    new Response(JSON.stringify({ message: "x", code: "rate_limited" }), {
      status: 429,
      headers: { "Retry-After": "60" }
    });
  await open();
  await upload();

  expect(document.querySelector('[role="alert"]')?.textContent).toContain(t("errors.rateLimited", { minutes: 1 }));
});

describe("the QR code of a document", () => {
  it("shows state, time and hash", async () => {
    answer = () => json({ data: { status: "completed", completed_at: "2026-12-30T10:00:00Z", sha256: "ab12" } });
    await open("?document=7c1e");

    expect(sent).toEqual(["/v1/verify/documents/7c1e"]);
    expect(text()).toContain(t("verify.state.completed"));
    expect(text()).toContain(t("verify.completedAt"));
    expect(text()).toContain("ab12");
  });

  it("tells that there is no such document", async () => {
    answer = () => json({ message: "Document not found", code: "not_found" }, 404);
    await open("?document=7c1e");

    expect(document.querySelector('[role="alert"]')?.textContent).toContain(t("verify.documentMissing"));
  });

  it("is not there without the parameter", async () => {
    await open();

    expect(sent).toEqual([]);
    expect(text()).not.toContain(t("verify.document"));
  });
});
