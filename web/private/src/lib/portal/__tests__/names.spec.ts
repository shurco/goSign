import { expect, it } from "vitest";
import { questionTitle } from "../display";
import { field, form } from "./form";

const unnamed = (id: string, more = {}) => field(id, "text", { name: "", ...more });

it("numbers unnamed fields of one type among all signers", () => {
  const two = form(unnamed("a"), field("n", "number", { name: "" }), unnamed("b", { role_id: "r2" }));
  expect(two.fields.map((found) => questionTitle(found, two))).toEqual(["Text 1", "Number 1", "Text 2"]);
});

it("prefers the translation and then the name, and takes spaces for no name", () => {
  const translated = field("a", "text", { translations: { en: "Town" } });
  const spaces = field("b", "text", { name: "   " });
  const all = form(translated, field("c"), spaces);
  expect(all.fields.map((found) => questionTitle(found, all))).toEqual(["Town", "c", "Text 3"]);
});

it("keeps the number when a condition hides an earlier field", () => {
  const hidden = unnamed("a", { rules: [{ action: "hide", match: "all", when: [{ field_id: "a", op: "is_empty" }] }] });
  const both = form(hidden, unnamed("b"));
  expect(questionTitle(both.fields[1], both)).toBe("Text 2");
});
