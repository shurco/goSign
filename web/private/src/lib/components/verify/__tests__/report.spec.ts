import { describe, expect, it } from "vitest";
import { checkRows, inkSteps, tone, verdict, type FileSignature, type FileStatus } from "../report";

const good: FileSignature = {
  integrity: "passed",
  coverage: "passed",
  trust: "passed",
  revocation: "passed",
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
  timestamp_at: "2026-12-30T10:00:05Z",
  expired_at: null,
  added_to_page: 0
};

const of = (status: FileStatus, ...signatures: FileSignature[]) => ({
  status,
  sha256: "ab",
  signatures,
  document: null
});
const marks = (status: FileStatus, ...signatures: FileSignature[]) =>
  Object.fromEntries(checkRows(of(status, ...signatures)).map((row) => [row.key, row.mark]));

describe("the four lines of a file", () => {
  it("passes all of them for a good file", () => {
    expect(marks("valid", good)).toEqual({
      "content.passed": "passed",
      "issuer.passed": "passed",
      "certificate.passed": "passed",
      "time.passed": "passed"
    });
  });

  it.each([
    ["failed integrity", { integrity: "failed" }, "content.failed"],
    ["failed coverage", { coverage: "failed" }, "content.failed"],
    ["coverage not passed", { coverage: "unknown" }, "content.failed"]
  ] as const)("says that the content differs: %s", (_, change, key) => {
    expect(marks("modified", { ...good, ...change })[key]).toBe("failed");
  });

  it("checks nothing of a signature that the server cannot read", () => {
    const unread = { ...good, integrity: "unknown", coverage: "unknown", trust: "unknown", revocation: "unknown" };

    expect(marks("unverified", { ...(unread as FileSignature), timestamp_at: null })).toEqual({
      "content.unknown": "unknown",
      "issuer.unknown": "unknown",
      "certificate.unknown": "unknown",
      "time.claimed": "unknown"
    });
  });

  it("takes the worst of two signatures", () => {
    const bad = { ...good, signer: "Stranger", trust: "failed", revocation: "failed", timestamp_at: null } as const;

    expect(marks("revoked", good, bad)).toEqual({
      "content.passed": "passed",
      "issuer.failed": "failed",
      "certificate.revoked": "failed",
      "time.claimed": "unknown"
    });
    expect(checkRows(of("revoked", good, bad))[2].name).toBe("Stranger");
  });

  it("keeps the issuer of an expired certificate and blames the certificate", () => {
    const rows = marks("untrusted", { ...good, trust: "failed", expired_at: "2026-06-01T12:00:00Z" });

    expect(rows["issuer.passed"]).toBe("passed");
    expect(rows["certificate.expired"]).toBe("failed");
  });

  it("does not call content unchanged if something was added to a page", () => {
    expect(marks("valid", good, { ...good, added_to_page: 2 })["content.added"]).toBe("unknown");
  });

  it("has no time to name if the file has none", () => {
    expect(marks("valid", { ...good, timestamp_at: null, signed_at: null })["time.none"]).toBe("unknown");
  });

  it("names the time of a broken time stamp that stands alone", () => {
    const rows = checkRows(of("modified", { ...good, level: "timestamp", coverage: "failed" }));

    expect(rows[3].at).toBe(good.timestamp_at);
  });

  it("has no lines without a signature, but says that a broken file differs", () => {
    expect(marks("unsigned")).toEqual({});
    expect(marks("unsigned", { ...good, level: "timestamp" })).toEqual({});
    expect(marks("modified")).toEqual({ "content.failed": "failed" });
  });
});

describe("the verdict", () => {
  const stranger = { ...good, trust: "failed" } as const;
  const own = { ...stranger, issued_here: true };
  const expired = { ...stranger, expired_at: "2026-06-01T12:00:00Z" };

  it.each(["valid", "modified", "revoked", "unverified", "unconfirmed", "unsigned"] as const)("is %s", (status) => {
    expect(verdict(of(status, own))).toBe(status);
  });

  it.each([
    ["the seal of this server", [own], "ownSeal"],
    ["a trusted one and the seal of this server", [good, own], "ownSeal"],
    ["a stranger next to the seal", [own, stranger], "untrusted"],
    ["an expired one", [good, expired], "expired"],
    ["an expired seal of this server", [{ ...expired, issued_here: true }], "expired"]
  ] as const)("of an untrusted file: %s", (_, signatures, expected) => {
    expect(verdict(of("untrusted", ...signatures))).toBe(expected);
  });

  it.each([
    ["valid", "mint"],
    ["modified", "red"],
    ["revoked", "red"],
    ["untrusted", "yellow"],
    ["unconfirmed", "yellow"],
    ["unverified", "yellow"],
    ["unsigned", "lilac"]
  ] as const)("colours %s %s", (status, colour) => {
    expect(tone(of(status, good))).toBe(colour);
  });

  it("is not green if something was added to a page", () => {
    expect(tone(of("valid", good, { ...good, added_to_page: 1 }))).toBe("yellow");
  });
});

describe("the line", () => {
  it("cuts a revoked signature, dots an unchecked one and draws a good one", () => {
    const steps = inkSteps(
      of("revoked", good, { ...good, revocation: "failed" }, { ...good, integrity: "unknown", coverage: "unknown" })
    );

    expect(steps.map((step) => step.state)).toEqual(["done", "declined", "waiting"]);
  });

  it("dots a signature whose revocation nobody could ask about", () => {
    expect(inkSteps(of("unconfirmed", { ...good, revocation: "unknown" }))[0].state).toBe("waiting");
  });

  it("is dotted without a signature", () => {
    expect(inkSteps(of("unsigned")).map((step) => step.state)).toEqual(["waiting", "waiting"]);
  });
});
