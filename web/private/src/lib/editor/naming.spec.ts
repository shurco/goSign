import { describe, expect, it } from "vitest";
import { showLocale } from "@/i18n/index.svelte";
import { cleanName, copyName, displayName, repeatedNames } from "./naming";
import { field, form } from "./testing";

showLocale("en");

describe("names of fields", () => {
  it.each([
    ["", ""],
    ["Full name", "Full name 2"],
    ["Full name 2", "Full name 3"],
    ["Line 9", "Line 10"],
    ["a".repeat(100), `${"a".repeat(98)} 2`]
  ])("copy of %j is %j", (name, copy) => {
    expect(copyName(name)).toBe(copy);
  });

  it("numbers a field without a name among the fields of its type of all signers", () => {
    const list = [field("a"), field("b", "date"), field("c", "text", { role_id: "r2" })];
    const names = list.map((item) => displayName(item, form(list)));
    expect(names).toEqual(["Text 1", "Date 1", "Text 2"]);
  });

  it("turns line breaks into a space and cuts after 100 characters", () => {
    expect(cleanName("a\r\nb\nc")).toBe("a b c");
    expect(cleanName("x".repeat(120))).toHaveLength(100);
  });

  it("marks equal names", () => {
    const list = [field("a", "text", { name: "City" }), field("b", "text", { name: "City" }), field("c")];
    expect([...repeatedNames(form(list))]).toEqual(["a", "b"]);
  });
});
