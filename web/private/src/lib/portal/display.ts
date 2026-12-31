// How a field and its answer are written for a person.
import type { Field } from "@/editor/form";
import { getLocale, t } from "@/i18n/index.svelte";
import { isAnswer } from "./answers";

/** The question in the language of the signer, else the name of the field, which the server allows to be empty. */
export function questionTitle(field: Field): string {
  return field.translations[getLocale()] || field.name || t("portal.unnamed");
}

function dateText(value: string): string {
  const date = new Date(`${value}T00:00:00Z`);
  if (Number.isNaN(date.getTime())) {
    return value;
  }
  const format: Intl.DateTimeFormatOptions = { day: "2-digit", month: "2-digit", year: "numeric", timeZone: "UTC" };
  return new Intl.DateTimeFormat(getLocale(), format).format(date);
}

/** A picture has no text: the caller shows it. */
export function answerText(field: Field, value: unknown): string {
  if (field.type === "checkbox") {
    return value === true ? t("portal.yes") : t("portal.no");
  }
  if (!isAnswer(value)) {
    return "";
  }
  if (Array.isArray(value)) {
    return value.join(", ");
  }
  if (typeof value === "object") {
    return String((value as { name?: string }).name ?? "");
  }
  const text = String(value);
  if (text.startsWith("data:image/")) {
    return "";
  }
  return field.type === "date" ? dateText(text) : text;
}
