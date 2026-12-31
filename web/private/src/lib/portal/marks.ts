// What stands on a page of the document: the answers of everybody and the place of the question.
import type { Field, Form, Place } from "@/editor/form";
import type { Answers } from "@/editor/rules";
import { answerText } from "./display";

export interface Mark {
  place: Place;
  text: string;
  image: string;
  current: boolean;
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

export function marksFor(form: Form, answers: Answers, pageId: string, current?: string): Mark[] {
  return form.fields.flatMap((field) =>
    field.places
      .filter((place) => place.page_id === pageId)
      .map((place) => {
        const value = answers[field.id] ?? (field.read_only ? field.default : undefined);
        return { place, ...contentOf(field, place, value), current: field.id === current };
      })
      .filter((mark) => mark.current || mark.text || mark.image)
  );
}
