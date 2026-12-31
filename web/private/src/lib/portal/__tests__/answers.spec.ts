import { describe, expect, it } from "vitest";
import type { FieldType } from "@/editor/form";
import { initialValues, numberFrom, sendValues } from "../answers";
import { marksFor } from "../marks";
import { validate } from "../validate";
import { field, form } from "./form";

const options = [
  { id: "a", label: "Design" },
  { id: "b", label: "Support" }
];
const picture = "data:image/png;base64,iVBORw0KGgo=";
const places = [{ page_id: "p1", x: 0, y: 0, w: 0.5, h: 0.05, cells: 4 }];

const cases: [FieldType, unknown, unknown][] = [
  ["text", "Mira", 1],
  ["number", "1,5", "one"],
  ["signature", picture, "Mira"],
  ["initials", picture, "data:image/gif;base64,x"],
  ["date", "2026-02-28", "2026-02-30"],
  ["image", picture, "x"],
  ["file", { file_id: "f" }, "scan.pdf"],
  ["checkbox", true, "yes"],
  ["radio", "Design", "Sales"],
  ["select", "Support", "Sales"],
  ["multiple", ["Design"], ["Sales"]],
  ["cells", "1234", "123"],
  ["stamp", picture, "x"],
  ["phone", "+1 555", 5]
];

describe.each(cases)("%s", (type, right, wrong) => {
  const asked = field("f", type, { options, places });

  it("takes a right answer and refuses a wrong one", () => {
    expect(validate(asked, right, true)).toBeNull();
    expect(validate(asked, wrong, true)).not.toBeNull();
  });

  it("asks for a required answer only", () => {
    expect(validate(asked, "", true)).not.toBeNull();
    expect(validate(asked, "", false)).toBeNull();
  });
});

describe("limits", () => {
  const check = { kind: "number" as const, min: 1, max: 10, step: null, pattern: "", message: "" };

  it("counts the boundary in", () => {
    const amount = field("n", "number", { check });
    expect([1, 10].map((n) => validate(amount, String(n), true))).toEqual([null, null]);
    expect(validate(amount, "0.9", true)).toEqual({ key: "portal.errors.min", params: { min: 1 } });
    expect(validate(amount, "10,1", true)).toEqual({ key: "portal.errors.max", params: { max: 10 } });
  });

  it("shows the words of the sender for a pattern", () => {
    const code = field("c", "text", {
      check: { ...check, min: null, max: null, pattern: "^\\d+$", message: "Digits" }
    });
    expect(validate(code, "12a", true)).toEqual({ message: "Digits" });
  });

  it("reads a comma as a point and keeps a minus", () => {
    expect(numberFrom("-2,5")).toBe(-2.5);
    expect(sendValues(form(field("n", "number")), "r1", { n: "-2,5" })).toEqual({ n: "-2.5" });
  });
});

describe("values and places", () => {
  it("starts from the default, the draft is stronger, the date of signing is today", () => {
    const document = form(field("a", "text", { default: "x" }), field("d", "date", { default: "{{date}}" }));
    const now = new Date("2026-05-04T10:00:00Z");
    expect(initialValues(document, "r1", {}, now)).toEqual({ a: "x", d: "2026-05-04" });
    expect(initialValues(document, "r1", { a: "y" }, now).a).toBe("y");
  });

  it("signs with the date of now, not with the one of the draft", () => {
    const document = form(field("d", "date", { default: "{{date}}" }));
    expect(initialValues(document, "r1", { d: "2026-05-01" }, new Date("2026-05-04T10:00:00Z")).d).toBe("2026-05-04");
    expect(sendValues(document, "r1", { d: "2026-05-04" }, new Date("2026-05-05T10:00:00Z")).d).toBe("2026-05-05");
  });

  it("shows no answer of a hidden field", () => {
    const when = [{ field_id: "v", op: "equals" as const, value: true }];
    const hidden = field("a", "text", { rules: [{ action: "show", match: "all", when }] });
    expect(marksFor(form(field("v", "checkbox"), hidden), { v: false, a: "x" }, "p1")).toEqual([]);
  });

  it("highlights every place of a field", () => {
    const three = field("a", "text", { places: [places[0], { ...places[0], y: 0.3 }, { ...places[0], y: 0.6 }] });
    expect(marksFor(form(three), {}, "p1", "a").filter((mark) => mark.current)).toHaveLength(3);
  });
});
