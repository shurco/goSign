// The rules of fields, evaluated as internal/docform/rules.go does it.
// fixtures/conditions.json runs on both sides and holds them together.
import type { Condition, Field, FieldType, Form, Operator, Rule } from "./form";

export interface FieldState {
  visible: boolean;
  required: boolean;
  disabled: boolean;
}

type RuledField = Pick<Field, "id" | "required" | "rules">;
export type Answers = Record<string, unknown>;

/** The ids of the fields in the rules, each once. */
export function dependsOn(field: { rules?: Rule[] }): string[] {
  return [...new Set((field.rules ?? []).flatMap((rule) => rule.when.map((condition) => condition.field_id)))];
}

function textOf(value: unknown): string {
  return typeof value === "object" && value !== null && !Array.isArray(value) ? "[object Object]" : String(value);
}

/** A number as a text: neither hexadecimal nor "Infinity" */
export const DECIMAL = /^[+-]?(\d+\.?\d*|\.\d+)([eE][+-]?\d+)?$/;

/** Number() for what the server reads too: hexadecimal and "Infinity" as text are not numbers. */
function numberOf(value: unknown): number {
  if (value === null || value === undefined) {
    return 0;
  }
  if (typeof value === "number" || typeof value === "boolean") {
    return Number(value);
  }
  if (typeof value !== "string" && !Array.isArray(value)) {
    return NaN;
  }
  const text = textOf(value).trim();
  if (!text) {
    return 0;
  }
  return DECIMAL.test(text) ? Number(text) : NaN;
}

/** A date as a date input and a condition hold it. Such texts sort as the days do. */
const dayShape = /^\d{4}-\d{2}-\d{2}$/;

const isDay = (value: unknown): value is string => typeof value === "string" && dayShape.test(value);

/** Compares two dates as days and everything else as numbers. */
export function greater(a: unknown, b: unknown): boolean {
  return isDay(a) && isDay(b) ? a > b : numberOf(a) > numberOf(b);
}

function isEmpty(value: unknown): boolean {
  return (
    value === null ||
    value === undefined ||
    value === "" ||
    value === false ||
    value === 0 ||
    (Array.isArray(value) && value.length === 0)
  );
}

/** ===, but two lists are never the same. */
function sameValue(a: unknown, b: unknown): boolean {
  return ["string", "number", "boolean"].includes(typeof a) && a === b;
}

/** What a condition says when the field it looks at has no answer. */
function holdsWithoutAnswer(condition: Condition): boolean {
  switch (condition.op) {
    case "is_empty":
      return true;
    case "equals":
      return condition.value === "";
    case "not_equals":
      return condition.value !== "";
    default:
      return false;
  }
}

export function holds(condition: Condition, answer: unknown): boolean {
  if (answer === null || answer === undefined) {
    return holdsWithoutAnswer(condition);
  }
  const { op, value } = condition;
  switch (op) {
    case "equals":
      return sameValue(answer, value);
    case "not_equals":
      return !sameValue(answer, value);
    case "contains":
      return textOf(answer).includes(textOf(value));
    case "not_contains":
      return !textOf(answer).includes(textOf(value));
    case "greater_than":
      return greater(answer, value);
    case "less_than":
      return greater(value, answer);
    case "is_empty":
      return isEmpty(answer);
    case "is_not_empty":
      return !isEmpty(answer);
    default:
      return false;
  }
}

function ruleHolds(rule: Rule, answerOf: (id: string) => unknown): boolean {
  const met = (condition: Condition) => holds(condition, answerOf(condition.field_id));
  return rule.match === "all" ? rule.when.every(met) : rule.when.some(met);
}

function stateOf(field: RuledField, answerOf: (id: string) => unknown): FieldState {
  const state = { visible: true, required: field.required, disabled: false };
  for (const rule of field.rules ?? []) {
    const met = ruleHolds(rule, answerOf);
    if (rule.action === "show") {
      state.visible = met;
    } else if (rule.action === "hide") {
      state.visible &&= !met;
    } else if (rule.action === "require") {
      state.required ||= met;
    } else if (rule.action === "disable") {
      state.disabled ||= met;
    }
  }
  return state;
}

/**
 * Evaluates the rules of every field. `values` are answers by field id. A hidden or disabled field
 * has no answer for the rules of other fields, whatever its value is.
 */
export function fieldStates(fields: readonly RuledField[], values: Answers): Map<string, FieldState> {
  const byId = new Map(fields.map((field) => [field.id, field]));
  const states = new Map<string, FieldState>();

  function answerOf(id: string): unknown {
    const state = states.get(id);
    if (state && (!state.visible || state.disabled)) {
      return null;
    }
    const value = values[id];
    if (typeof value === "object" && value !== null && "file_id" in value) {
      return (value as { name?: string }).name ?? ""; // a rule about a file looks at its name
    }
    return typeof value === "string" && !value.trim() ? "" : value;
  }

  function visit(field: RuledField): void {
    if (states.has(field.id)) {
      return;
    }
    // Ends a cycle, which the server does not let through
    states.set(field.id, { visible: true, required: field.required, disabled: false });
    for (const id of dependsOn(field)) {
      const source = byId.get(id);
      if (source) {
        visit(source);
      }
    }
    states.set(field.id, stateOf(field, answerOf));
  }

  fields.forEach(visit);
  return states;
}

/** The operators that can say something about an answer of the type. */
export function operatorsFor(type: FieldType): Operator[] {
  const presence: Operator[] = ["is_empty", "is_not_empty"];
  switch (type) {
    case "checkbox":
      return ["is_not_empty", "is_empty"];
    case "number":
    case "date":
      return ["equals", "not_equals", "greater_than", "less_than", ...presence];
    case "radio":
    case "select":
      return ["equals", "not_equals", ...presence];
    case "multiple":
      return ["contains", "not_contains", ...presence];
    case "text":
    case "cells":
    case "phone":
      return ["equals", "not_equals", "contains", "not_contains", ...presence];
    default:
      return presence;
  }
}

/** Whether the rules of the field lead to the target, directly or over other fields. */
export function reaches(fields: readonly Field[], fromId: string, targetId: string): boolean {
  const byId = new Map(fields.map((field) => [field.id, field]));
  const seen = new Set<string>();
  const visit = (id: string): boolean =>
    dependsOn(byId.get(id) ?? {}).some((next) => {
      if (next === targetId) {
        return true;
      }
      const fresh = !seen.has(next);
      seen.add(next);
      return fresh && visit(next);
    });
  return visit(fromId);
}

export type Blocked = "itself" | "cycle" | "later";

/** Why a field cannot be a source of the rules of another one, null if it can. */
export function blockedSource(form: Form, field: Field, source: Field): Blocked | null {
  if (source.id === field.id) {
    return "itself";
  }
  if (reaches(form.fields, source.id, field.id)) {
    return "cycle";
  }
  const turn = (roleId: string) => form.roles.findIndex((role) => role.id === roleId);
  return turn(source.role_id) > turn(field.role_id) ? "later" : null;
}

/** Several rules about what is seen argue: each later "show" takes the decision of the earlier ones. */
export function rulesArgue(rules: readonly Rule[]): boolean {
  return rules.filter((rule) => rule.action === "show" || rule.action === "hide").length > 1;
}
