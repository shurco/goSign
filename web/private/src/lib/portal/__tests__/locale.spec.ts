import { afterEach, expect, it, vi } from "vitest";
import { keepLocale, pickLocale } from "../locale";

const stored = new Map<string, string>();

afterEach(() => {
  stored.clear();
  vi.unstubAllGlobals();
});

it("takes the choice of this page first, then the language of the document, never the one of the cabinet", () => {
  vi.stubGlobal("localStorage", {
    getItem: (key: string) => stored.get(key) ?? null,
    setItem: (key: string, value: string) => stored.set(key, value)
  });
  vi.stubGlobal("navigator", { language: "it-IT" });
  stored.set("locale", "de");

  expect(pickLocale("secret", "ru")).toBe("ru");
  expect(pickLocale("secret")).toBe("it");
  keepLocale("secret", "fr");
  expect(pickLocale("secret", "ru")).toBe("fr");
  expect(pickLocale("other", "ru")).toBe("ru");
  expect([...stored.keys()].join()).not.toContain("secret");
});
