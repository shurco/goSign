import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { pageAfterSignIn } from "../invitation";

describe("pageAfterSignIn", () => {
  beforeEach(() => {
    vi.stubGlobal("localStorage", { getItem: () => null });
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it.each(["/documents", "/templates?query=a#b"])("goes to the page %s that was asked for", (path) => {
    expect(pageAfterSignIn(path)).toBe(path);
  });

  it.each(["https://x.test", "//x.test", "/\\x.test", "/\t/x.test", "documents", "javascript:alert(1)", "", null])(
    "does not follow %j",
    (path) => {
      expect(pageAfterSignIn(path)).toBe("/dashboard");
    }
  );
});
