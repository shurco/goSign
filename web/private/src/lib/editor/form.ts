// The shape of a template form. Its owner is internal/docform, the keys here are its JSON keys.

/** The kind of data of a field type that is dragged onto a page. */
export const TYPE_DATA = "application/x-firmisto-type";

/** The default value that becomes the date of signing. */
export const SIGNING_DATE = "{{date}}";

/** The format of a date without one, see pkg/pdf/overlay/format.go. */
export const DEFAULT_DATE_FORMAT = "DD/MM/YYYY";

export const FIELD_TYPES = [
  "text",
  "number",
  "signature",
  "initials",
  "date",
  "image",
  "file",
  "checkbox",
  "radio",
  "select",
  "multiple",
  "cells",
  "stamp",
  "phone"
] as const;
export type FieldType = (typeof FIELD_TYPES)[number];

/** "" means no check. */
export type CheckKind = "" | "number" | "length" | "pattern";

export const SIGN_METHODS = ["drawn", "typed", "upload"] as const;
export type SignMethod = (typeof SIGN_METHODS)[number];

export const RULE_ACTIONS = ["show", "hide", "require", "disable"] as const;
export type RuleAction = (typeof RULE_ACTIONS)[number];

export const RULE_MATCHES = ["all", "any"] as const;
export type RuleMatch = (typeof RULE_MATCHES)[number];

export const OPERATORS = [
  "equals",
  "not_equals",
  "contains",
  "not_contains",
  "greater_than",
  "less_than",
  "is_empty",
  "is_not_empty"
] as const;
export type Operator = (typeof OPERATORS)[number];

export interface Role {
  id: string;
  name: string;
}

export interface Page {
  id: string;
  file_id: string;
  name: string;
  sha256: string;
}

export interface Hint {
  title: string;
  text: string;
}

export interface Option {
  id: string;
  label: string;
}

export interface Check {
  kind: CheckKind;
  min: number | null;
  max: number | null;
  step: number | null;
  pattern: string;
  message: string;
}

export interface Look {
  format: string;
  size: number;
  color: string;
  style: string;
  align: string;
  methods: SignMethod[];
  show_id: boolean;
  with_logo: boolean;
  reasons: string[];
}

export interface Condition {
  field_id: string;
  op: Operator;
  value: unknown;
}

export interface Rule {
  action: RuleAction;
  match: RuleMatch;
  when: Condition[];
}

/** Where a field stands: parts 0..1 of the visible page, from its top left corner. */
export interface Place {
  page_id: string;
  x: number;
  y: number;
  w: number;
  h: number;
  option_id?: string;
  cells?: number;
}

export interface Field {
  id: string;
  type: FieldType;
  role_id: string;
  name: string;
  /** What a program calls the field, such as the name of a field of a PDF form */
  external_name?: string;
  translations: Record<string, string>;
  hint: Hint;
  required: boolean;
  read_only: boolean;
  default: unknown;
  options: Option[];
  check: Check;
  look: Look;
  rules: Rule[];
  places: Place[];
}

export interface Form {
  version: number;
  title: string;
  locale: string;
  timezone: string;
  roles: Role[];
  pages: Page[];
  fields: Field[];
}

/** Whether the answer of such a field is one or several of its options. */
export function hasOptions(type: FieldType): boolean {
  return type === "radio" || type === "select" || type === "multiple";
}
