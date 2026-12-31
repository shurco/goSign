import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import type { Field, Rule } from "./form";
import { fieldStates, type Answers, type FieldState } from "./rules";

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
