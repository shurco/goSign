// The checks of a text, and whether a value passes what the field asks of it.
import type { Check, Field } from "./form";
import { SIGNING_DATE } from "./form";

/** Patterns that both the browser and RE2 of the server read the same way. */
export const PRESETS = {
  email: "^[^@\\s]+@[^@\\s]+\\.[^@\\s]+$",
  url: "^https?://[^\\s]+$",
  digits: "^[0-9]+$",
  letters: "^[A-Za-zÀ-ÖØ-öø-ÿĀ-žА-Яа-яЁё ]+$",
  ssn: "^\\d{3}-\\d{2}-\\d{4}$",
  ein: "^\\d{2}-\\d{7}$",
  zip: "^\\d{5}(-\\d{4})?$"
} as const;

export type CheckChoice = "none" | "length" | "custom" | keyof typeof PRESETS;

export const CHECK_CHOICES: CheckChoice[] = [
  "none",
  "length",
  ...(Object.keys(PRESETS) as (keyof typeof PRESETS)[]),
  "custom"
];

export function checkChoice(check: Check): CheckChoice {
  if (check.kind === "length") {
    return "length";
  }
  if (check.kind !== "pattern") {
    return "none";
  }
  const preset = Object.entries(PRESETS).find(([, pattern]) => pattern === check.pattern);
  return preset ? (preset[0] as CheckChoice) : "custom";
}

export function checkFor(choice: CheckChoice): Check {
  const empty: Check = { kind: "", min: null, max: null, step: null, pattern: "", message: "" };
  if (choice === "none") {
    return empty;
  }
  if (choice === "length") {
    return { ...empty, kind: "length" };
  }
  return { ...empty, kind: "pattern", pattern: choice === "custom" ? "" : PRESETS[choice] };
}

/** What a browser reads and RE2 does not: the escapes \u and \c, and a class of nothing. */
const JS_ONLY = /(^|[^\\])(\\\\)*\\[uc]|\[\^\](?!\])/;

/** RE2 counts no further than this */
const REPEAT_LIMIT = 1000;

const repeatsTooMuch = (pattern: string) =>
  [...pattern.matchAll(/\{(\d+),?(\d*)\}/g)].some(([, min, max]) => Math.max(+min, +max) > REPEAT_LIMIT);

/** Why the server cannot use a pattern, "" if it can. RE2 has no look around and no back references. */
export function patternError(pattern: string): "" | "lookaround" | "backreference" | "syntax" {
  if (/\(\?<?[=!]/.test(pattern)) {
    return "lookaround";
  }
  if (/(^|[^\\])(\\\\)*\\[1-9k]/.test(pattern)) {
    return "backreference";
  }
  if (JS_ONLY.test(pattern) || repeatsTooMuch(pattern)) {
    return "syntax";
  }
  try {
    new RegExp(pattern);
    return "";
  } catch {
    return "syntax";
  }
}

export function isAnswer(value: unknown): boolean {
  if (Array.isArray(value)) {
    return value.length > 0;
  }
  return value !== null && value !== undefined && value !== false && (typeof value !== "string" || !!value.trim());
}

const outOfLimits = (value: number, { min, max }: Check) =>
  (min !== null && value < min) || (max !== null && value > max);

const matches = (text: string, pattern: string) => !!patternError(pattern) || new RegExp(pattern).test(text);

function textPasses(field: Field, text: string): boolean {
  if (field.type === "text" && field.check.kind === "length" && outOfLimits(text.length, field.check)) {
    return false;
  }
  if (field.type === "cells") {
    const cells = field.places[0]?.cells ?? 0;
    if (text.length > cells || (text.length < cells && !field.read_only)) {
      return false;
    }
  }
  return matches(text, field.check.pattern);
}

/** Whether the value of the author passes the checks, as internal/docform does it for an answer. */
export function valuePasses(field: Field, value: unknown): boolean {
  if (!isAnswer(value) || (field.type === "date" && value === SIGNING_DATE)) {
    return true;
  }
  const labels = field.options.map((option) => option.label);
  switch (field.type) {
    case "number": {
      const number = Number(value);
      return Number.isFinite(number) && !outOfLimits(number, field.check);
    }
    case "radio":
    case "select":
      return labels.includes(value as string);
    case "multiple":
      return (value as string[]).every((label) => labels.includes(label));
    case "text":
    case "cells":
    case "phone":
      return textPasses(field, String(value));
    default:
      return true;
  }
}
