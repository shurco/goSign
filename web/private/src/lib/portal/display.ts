// How a field and its answer are written for a person.
import type { Field, Form } from "@/editor/form";
import { displayName } from "@/editor/naming";
import { getLocale, t } from "@/i18n/index.svelte";
import { isAnswer } from "./answers";
import { formatDate, formatNumber } from "./format";

/** The question in the language of the signer, else the name of the field as the author sees it. */
export function questionTitle(field: Field, form: Form): string {
  return field.translations[getLocale()]?.trim() || displayName(field, form);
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
  if (field.type === "date") {
    return formatDate(text, field.look.format);
  }
  return field.type === "number" ? formatNumber(text, field.look.format) : text;
}
