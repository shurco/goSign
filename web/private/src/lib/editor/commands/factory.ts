// A new field and what a type allows.
import { v4 } from "uuid";
import { t } from "@/i18n/index.svelte";
import {
  DEFAULT_DATE_FORMAT,
  hasOptions,
  SIGN_METHODS,
  SIGNING_DATE,
  type Field,
  type FieldType,
  type Look,
  type Option
} from "../form";

export const DEFAULT_CELLS = 10;

/** Not crypto.randomUUID, which a browser has only on HTTPS and localhost: a self-hosted server may use plain HTTP. */
export const newId = (): string => v4();

export const isSignatureType = (type: FieldType): boolean =>
  type === "signature" || type === "initials" || type === "stamp";

/** The server does not save a signature, initials or a stamp without a place. */
export const canBeUnplaced = (type: FieldType): boolean => !isSignatureType(type);

/** Types whose answer is printed as text, so its look can be set. */
export const hasTextLook = (type: FieldType): boolean => ["text", "number", "date", "cells", "select"].includes(type);

export const canBeReadOnly = (type: FieldType): boolean => type === "text" || type === "number" || type === "stamp";

/** The default of the right kind for a type without an answer of the author. */
export function emptyDefault(type: FieldType): unknown {
  if (type === "checkbox") {
    return false;
  }
  return type === "multiple" ? [] : "";
}

export function newOption(label = ""): Option {
  return { id: newId(), label };
}

/** The order of month and day that the browser of the author expects, whatever the language of the screen. */
function dateFormat(): string {
  return navigator.language.endsWith("-US") ? "MM/DD/YYYY" : DEFAULT_DATE_FORMAT;
}

function newLook(type: FieldType): Look {
  return {
    format: type === "date" ? dateFormat() : "",
    size: 0,
    color: "",
    style: "",
    align: "",
    methods: type === "stamp" ? ["upload"] : isSignatureType(type) ? [...SIGN_METHODS] : [],
    show_id: isSignatureType(type),
    with_logo: type === "stamp",
    reasons: []
  };
}

export function newField(type: FieldType, roleId: string, id = newId()): Field {
  return {
    id,
    type,
    role_id: roleId,
    name: "",
    translations: {},
    hint: { title: "", text: "" },
    required: type !== "checkbox",
    read_only: false,
    default: type === "date" ? SIGNING_DATE : emptyDefault(type),
    options: hasOptions(type) ? [newOption(t("layout.options.yes")), newOption(t("layout.options.no"))] : [],
    check: { kind: type === "number" ? "number" : "", min: null, max: null, step: null, pattern: "", message: "" },
    look: newLook(type),
    rules: [],
    places: []
  };
}
