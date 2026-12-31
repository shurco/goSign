import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import type { Field, Rule } from "./form";
import { blockedSource, fieldStates, operatorsFor, reaches, type Answers, type FieldState } from "./rules";
import { field, form } from "./testing";

interface Case {
  name: string;
  required: boolean;
  rules: Rule[];
  /** After the target, so the order of the list does not help */
  fields?: Partial<Field>[];
  values: Answers;
  state: FieldState;
}

const file = resolve(import.meta.dirname, "../../../../../fixtures/conditions.json");
const cases = JSON.parse(readFileSync(file, "utf8")) as Case[];

describe("fieldStates", () => {
  it.each(cases)("$name", ({ required, rules, fields = [], values, state }) => {
    const target = { id: "target", required, rules };
    const others = fields.map((field) => ({ id: field.id!, required: false, rules: field.rules ?? [] }));
    expect(fieldStates([target, ...others], values).get("target")).toEqual(state);
  });
});

describe("sources of rules", () => {
  const about = (id: string): Rule => ({
    action: "show",
    match: "all",
    when: [{ field_id: id, op: "is_not_empty", value: null }]
  });
  const circle = [field("a"), field("b", "text", { rules: [about("a")] }), field("c", "text", { rules: [about("b")] })];

  it("refuses a circle of three fields", () => {
    const state = form(circle);
    expect(reaches(state.fields, "c", "a")).toBe(true);
    expect(blockedSource(state, circle[0], circle[2])).toBe("cycle");
    expect(blockedSource(state, circle[0], circle[0])).toBe("itself");
    expect(blockedSource(state, circle[2], circle[0])).toBeNull();
  });

  it("refuses a signer who signs later", () => {
    const later = field("d", "text", { role_id: "r2" });
    expect(blockedSource(form([later]), field("a"), later)).toBe("later");
  });

  it("narrows the operators by the type", () => {
    expect(operatorsFor("checkbox")).toEqual(["is_not_empty", "is_empty"]);
    expect(operatorsFor("date")).toContain("greater_than");
    expect(operatorsFor("text")).not.toContain("greater_than");
  });
});
