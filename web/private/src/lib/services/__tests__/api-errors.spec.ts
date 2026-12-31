import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { afterEach, describe, expect, it } from "vitest";
import { messages, setLocale, SUPPORTED_LOCALES, t, type Locale } from "@/i18n/index.svelte";
import { apiError, ApiError } from "../api";
import { errorText } from "../api-errors";

// The list of the server, so a new code without a text fails here.
const source = readFileSync(resolve(import.meta.dirname, "../../../../../../pkg/utils/webutil/codes.go"), "utf8");
const codes = [...source.matchAll(/\bCode\w+\s*=\s*"(\w+)"/g)].map((match) => match[1]);

/** Refusals that api.ts translates when it reads the answer, and where their text is. */
const translatedByApi: Record<string, string> = { forbidden: "forbidden", rate_limited: "rateLimited" };

const locales = Object.keys(SUPPORTED_LOCALES) as Locale[];

afterEach(() => setLocale("en"));

it("reads the list of codes", () => {
  expect(codes).toContain("unauthorized");
  expect(codes).toContain("pdf_hidden_layers");
  expect(codes.length).toBeGreaterThanOrEqual(64);
});

describe.each(locales)("texts in %s", (locale) => {
  const own = messages[locale] as any;

  it.each(codes)("has a text for %s", async (code) => {
    setLocale(locale);
    const response = new Response(JSON.stringify({ message: "raw server text", code }), {
      status: code === "rate_limited" ? 429 : 400
    });

    const text = errorText(await apiError(response));

    const expected = translatedByApi[code]
      ? own.errors[translatedByApi[code]]
      : code.startsWith("pdf_")
        ? own.templates.pdfErrors[code]
        : own.apiErrors[code];
    expect(expected).toBeTruthy();
    expect(text).toBe(expected.replace("{minutes}", "1"));
  });
});

it("has no text for a code that the server does not have", () => {
  const known = Object.keys((messages.en as any).apiErrors);
  expect(known.filter((code) => !codes.includes(code))).toEqual([]);
});

it("puts the data of the answer into the text", () => {
  const error = new ApiError(422, "raw", "pdf_value_without_appearance", { field: "city" });
  expect(errorText(error)).toContain('"city"');
});

it.each([undefined, "something_new", "other"])("does not show the answer of the server for the code %s", (code) => {
  setLocale("ru");
  expect(errorText(new ApiError(500, "pq: relation does not exist", code))).toBe(t("errors.generic"));
});

it("tells a lost connection from other errors", () => {
  expect(errorText(new TypeError("Failed to fetch"))).toBe(t("errors.network"));
  expect(errorText(new Error("boom"))).toBe(t("errors.generic"));
});
