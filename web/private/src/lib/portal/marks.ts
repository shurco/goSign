// What stands on a page of the document: the answers of everybody and the place of the question.
import { isAnswer } from "@/editor/checks";
import type { Field, Form, Place } from "@/editor/form";
import { fieldStates, type Answers } from "@/editor/rules";
import { answerText } from "./display";

export interface Mark {
  field: Field;
  place: Place;
  text: string;
  image: string;
  current: boolean;
  /** A field the signer is asked about: it has a place to see also without an answer */
  own: boolean;
  empty: boolean;
}

function contentOf(field: Field, place: Place, value: unknown): { text: string; image: string } {
  if (place.option_id) {
    const label = field.options.find((option) => option.id === place.option_id)?.label;
    const chosen = Array.isArray(value) ? value.includes(label) : value === label;
    return { text: chosen ? "✓" : "", image: "" };
  }
  if (typeof value === "string" && value.startsWith("data:image/")) {
    return { text: "", image: value };
  }
  if (field.type === "checkbox") {
    return { text: value === true ? "✓" : "", image: "" };
  }
  return { text: answerText(field, value), image: "" };
}

export function marksFor(
  form: Form,
  answers: Answers,
  pageId: string,
  current?: string,
  asked = new Set<string>()
): Mark[] {
  const states = fieldStates(form.fields, answers);
  const visible = form.fields.filter((field) => states.get(field.id)!.visible);
  return visible.flatMap((field) =>
    field.places
      .filter((place) => place.page_id === pageId)
      .map((place) => {
        const value = answers[field.id] ?? (field.read_only ? field.default : undefined);
        const state = { current: field.id === current, own: asked.has(field.id), empty: !isAnswer(value) };
        return { field, place, ...contentOf(field, place, value), ...state };
      })
      .filter((mark) => mark.current || mark.own || mark.text || mark.image)
  );
}
