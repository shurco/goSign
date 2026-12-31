// How a field and its answer are written for a person.
import { isAnswer } from "@/editor/checks";
import type { Field, Form } from "@/editor/form";
import { displayName } from "@/editor/naming";
import { formatDate, formatNumber } from "@/editor/print";
import { getLocale, t } from "@/i18n/index.svelte";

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
  // The PDF prints a value of the author as it is stored: with a comma it reads no number. The signer's own
  // number is sent with a point, see sendValues.
  const stored = field.read_only && text.includes(",");
  return field.type === "number" && !stored ? formatNumber(text.replace(",", "."), field.look.format) : text;
}
