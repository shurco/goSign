// The answers of the signer: what they start with, what the rules see and what is sent.
import { SIGNING_DATE, type Field, type FieldType, type Form } from "@/editor/form";
import { fieldStates, type Answers } from "@/editor/rules";

/** Pictures that stand for the signer. They stay in the memory of the tab until the signing. */
export function isSignature(type: FieldType): boolean {
  return type === "signature" || type === "initials" || type === "stamp";
}

/** What the page holds before an answer, as the server does. */
export function noAnswer(type: FieldType): unknown {
  return type === "checkbox" ? false : type === "multiple" ? [] : "";
}

/** The date of a moment in the time zone of the form, as a date field writes it. */
export function dateIn(timezone: string | undefined, now: Date): string {
  const parts: Intl.DateTimeFormatOptions = { year: "numeric", month: "2-digit", day: "2-digit" };
  try {
    return new Intl.DateTimeFormat("en-CA", { ...parts, timeZone: timezone || "UTC" }).format(now);
  } catch {
    return new Intl.DateTimeFormat("en-CA", { ...parts, timeZone: "UTC" }).format(now);
  }
}

function startOf(field: Field, form: Form, now: Date): unknown {
  if (field.default === SIGNING_DATE) {
    return dateIn(form.timezone, now);
  }
  return field.default ?? noAnswer(field.type);
}

const ownFields = (form: Form, roleId: string) => form.fields.filter((field) => field.role_id === roleId);

/** The values the signer starts with: the draft is stronger than the value by default. */
export function initialValues(form: Form, roleId: string, draft: Answers = {}, now = new Date()): Answers {
  const values: Answers = {};
  for (const field of ownFields(form, roleId)) {
    const typed = !field.read_only && !isSignature(field.type) && field.default !== SIGNING_DATE;
    const kept = typed && field.id in draft;
    values[field.id] = kept ? draft[field.id] : startOf(field, form, now);
  }
  return values;
}

/** Every answer that the rules see: the ones of the signers before and the own ones. */
export function allAnswers(others: Answers, own: Answers): Answers {
  return { ...others, ...own };
}

/** The fields the signer fills that the rules show and leave open. */
export function fillable(form: Form, roleId: string, answers: Answers): Field[] {
  const states = fieldStates(form.fields, answers);
  return ownFields(form, roleId).filter((field) => {
    const state = states.get(field.id);
    return !field.read_only && state?.visible && !state.disabled;
  });
}

/** What goes into the draft: no hidden answer and no signature. */
export function draftValues(form: Form, roleId: string, answers: Answers): Answers {
  const kept = fillable(form, roleId, answers).filter((field) => !isSignature(field.type));
  return Object.fromEntries(kept.map((field) => [field.id, answers[field.id]]));
}

const decimal = /^[+-]?(\d+\.?\d*|\.\d+)([eE][+-]?\d+)?$/;

/** A comma and a point are the same. NaN if the text is not a number. */
export function numberFrom(value: unknown): number {
  const text = String(value).trim().replace(",", ".");
  return decimal.test(text) ? Number(text) : NaN;
}

/** Whether the value fills a required field, as the server counts it. */
export function isAnswer(value: unknown): boolean {
  if (value === null || value === undefined || value === false) {
    return false;
  }
  return Array.isArray(value) ? value.length > 0 : typeof value !== "string" || value.trim() !== "";
}

/** The values to sign: nothing hidden, and numbers written as the server reads them. */
export function sendValues(form: Form, roleId: string, answers: Answers, now = new Date()): Answers {
  return Object.fromEntries(
    fillable(form, roleId, answers).map((field) => {
      // Nobody is asked for the date of signing: it is the one of now, not of the day the page was opened
      const value = field.default === SIGNING_DATE ? dateIn(form.timezone, now) : answers[field.id];
      const number = field.type === "number" && isAnswer(value);
      return [field.id, number ? String(value).trim().replace(",", ".") : value];
    })
  );
}
