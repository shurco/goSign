import { describe, expect, it } from "vitest";
import { safeRedirect } from "../guards";

describe("safeRedirect", () => {
  it.each(["/", "/documents", "/documents?group=mine&q=a%20b", "/templates/t1/edit"])("accepts %s", (path) => {
    expect(safeRedirect(path)).toBe(path);
  });

  it.each([
    "https://x.test",
    "//x.test",
    "/\\x.test",
    "/\t/x.test", // a browser drops the tab and reads "//x.test"
    "/\n/x.test",
    "javascript:alert(1)",
    "documents",
    ""
  ])("refuses %j", (value) => {
    expect(safeRedirect(value)).toBeNull();
  });

  it("has nothing to return without the parameter", () => {
    expect(safeRedirect(null)).toBeNull();
  });
});
