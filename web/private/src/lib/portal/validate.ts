// What is wrong with an answer, checked as internal/docform/validate.go does it.
import type { Field } from "@/editor/form";
import { isAnswer } from "@/editor/checks";
import { numberFrom } from "./answers";
import { dataSize, MAX_PICTURE } from "./picture";

/** A key of a text, or the text that the sender wrote for a pattern. */
export type Problem = { key: string; params?: Record<string, unknown> } | { message: string };

const problem = (key: string, params?: Record<string, unknown>): Problem => ({ key, params });
const invalid = () => problem("portal.errors.invalid");

function missing(field: Field): Problem {
  switch (field.type) {
    case "signature":
    case "initials":
      return problem("portal.errors.signature");
    case "checkbox":
      return problem("portal.errors.agree");
    case "radio":
    case "select":
    case "multiple":
      return problem("portal.errors.choose");
    case "file":
    case "image":
    case "stamp":
      return problem("portal.errors.attach");
    default:
      return problem("portal.errors.required");
  }
}

function checkPattern(field: Field, text: string): Problem | null {
  let pattern: RegExp;
  try {
    pattern = new RegExp(field.check.pattern);
  } catch {
    return null; // written for the server only: it decides
  }
  if (pattern.test(text)) {
    return null;
  }
  return field.check.message ? { message: field.check.message } : problem("portal.errors.format");
}

function checkText(field: Field, text: string): Problem | null {
  const { min, max } = field.check;
  if (min !== null && text.length < min) {
    return problem("portal.errors.minLength", { count: min });
  }
  if (max !== null && text.length > max) {
    return problem("portal.errors.maxLength", { count: max });
  }
  return checkPattern(field, text);
}

function checkNumber(field: Field, value: unknown): Problem | null {
  const number = numberFrom(value);
  const { min, max } = field.check;
  if (!Number.isFinite(number)) {
    return problem("portal.errors.number");
  }
  if (min !== null && number < min) {
    return problem("portal.errors.min", { min });
  }
  return max !== null && number > max ? problem("portal.errors.max", { max }) : null;
}

function checkCells(field: Field, text: string): Problem | null {
  const cells = field.places[0]?.cells ?? 0;
  return text.length === cells ? checkPattern(field, text) : problem("portal.errors.cells", { count: cells });
}

function checkDate(text: string): Problem | null {
  const date = new Date(`${text}T00:00:00Z`);
  const real = !Number.isNaN(date.getTime()) && date.toISOString().startsWith(text);
  return /^\d{4}-\d{2}-\d{2}$/.test(text) && real ? null : problem("portal.errors.date");
}

function checkPicture(url: string): Problem | null {
  if (!/^data:image\/(png|jpeg);base64,/.test(url)) {
    return invalid();
  }
  return dataSize(url) > MAX_PICTURE ? problem("portal.errors.pictureLarge") : null;
}

const hasOption = (field: Field, label: unknown) => field.options.some((option) => option.label === label);

function checkTextAnswer(field: Field, text: string): Problem | null {
  switch (field.type) {
    case "text":
      return checkText(field, text);
    case "phone":
      return checkPattern(field, text);
    case "cells":
      return checkCells(field, text);
    case "date":
      return checkDate(text);
    case "radio":
    case "select":
      return hasOption(field, text) ? null : invalid();
    default:
      return checkPicture(text);
  }
}

export function validate(field: Field, value: unknown, required: boolean): Problem | null {
  if (!isAnswer(value)) {
    return required ? missing(field) : null;
  }
  switch (field.type) {
    case "checkbox":
      return value === true ? null : invalid();
    case "number":
      return checkNumber(field, value);
    case "multiple":
      return Array.isArray(value) && value.every((label) => hasOption(field, label)) ? null : invalid();
    case "file":
      return typeof value === "object" && value !== null && "file_id" in value ? null : invalid();
    default:
      return typeof value === "string" ? checkTextAnswer(field, value) : invalid();
  }
}
