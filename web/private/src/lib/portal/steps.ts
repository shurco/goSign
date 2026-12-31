// The way of the signer, one screen at a time.
import { SIGNING_DATE, type Field, type Form } from "@/editor/form";
import type { Answers } from "@/editor/rules";
import { fillable } from "./answers";
import type { Me } from "./types";

export type Step =
  { kind: "identify" | "intro" | "review"; key: string } | { kind: "question"; key: string; field: Field };

/** The date of signing is set by itself, so it is not asked. */
const isAsked = (field: Field) => !(field.type === "date" && field.default === SIGNING_DATE);

export function stepsFor(form: Form, answers: Answers, me: Me): Step[] {
  const unknown = !me.name || !me.email;
  return [
    ...(unknown ? [{ kind: "identify" as const, key: "identify" }] : []),
    { kind: "intro", key: "intro" },
    ...fillable(form, me.role_id ?? "", answers)
      .filter(isAsked)
      .map((field) => ({ kind: "question" as const, key: field.id, field })),
    { kind: "review", key: "review" }
  ];
}

/**
 * The step of a key. A question that a condition has taken away gives its place to the next one of
 * the form; any other unknown key is the start.
 */
export function resolveStep(steps: Step[], form: Form, key: string | undefined): Step {
  const found = steps.find((step) => step.key === key);
  if (found) {
    return found;
  }
  const at = form.fields.findIndex((field) => field.id === key);
  if (at < 0) {
    return steps[0];
  }
  const later = new Set(form.fields.slice(at + 1).map((field) => field.id));
  return steps.find((step) => later.has(step.key)) ?? steps[steps.length - 1];
}
