import type { FieldType } from "../form";

/** Names of icons in lib/assets/svg */
export const TYPE_ICONS: Record<FieldType, string> = {
  text: "text-size",
  number: "number",
  signature: "writing-sign",
  initials: "letter-case-upper",
  date: "calendar",
  image: "photo",
  file: "paperclip",
  checkbox: "checkbox",
  radio: "circle-dot",
  select: "select",
  multiple: "checks",
  cells: "columns-3",
  stamp: "rubber-stamp",
  phone: "phone-check"
};
