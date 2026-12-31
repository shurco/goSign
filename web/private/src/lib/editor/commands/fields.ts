// Commands over fields. Each returns a new form and leaves the old one as it was: undo keeps it.
import { hasOptions, type Field, type FieldType, type Form, type Place } from "../form";
import { cleanName } from "../naming";
import { canBeReadOnly, DEFAULT_CELLS, hasTextLook, newField } from "./factory";

export type Command = (form: Form) => Form;

/** Changes the fields that `change` returns another object for. The form stays the same without one. */
export function mapFields(form: Form, change: (field: Field) => Field): Form {
  const fields = form.fields.map(change);
  return fields.some((field, index) => field !== form.fields[index]) ? { ...form, fields } : form;
}

/** The server saves no more. */
export const FIELD_LIMIT = 500;

/** A command about one field of the form. Without such a field it changes nothing. */
export function withField(fieldId: string, change: (form: Form, field: Field) => Form): Command {
  return (form) => {
    const field = form.fields.find((candidate) => candidate.id === fieldId);
    return field ? change(form, field) : form;
  };
}

export const addFields =
  (added: Field[]): Command =>
  (form) =>
    added.length && form.fields.length + added.length <= FIELD_LIMIT
      ? { ...form, fields: [...form.fields, ...added] }
      : form;

export const updateField =
  (id: string, patch: Partial<Field>): Command =>
  (form) =>
    mapFields(form, (field) => {
      if (field.id !== id) {
        return field;
      }
      return { ...field, ...patch, ...(patch.name === undefined ? {} : { name: cleanName(patch.name) }) };
    });

export const updateFields =
  (ids: readonly string[], patch: Partial<Pick<Field, "role_id" | "required">>): Command =>
  (form) =>
    mapFields(form, (field) => {
      if (!ids.includes(field.id)) {
        return field;
      }
      // A phone number is always required
      return { ...field, ...patch, ...(field.type === "phone" ? { required: true } : {}) };
    });

/** Takes away the conditions that look at one of the fields, and the rules that are left empty. */
function withoutSources(field: Field, gone: ReadonlySet<string>): Field {
  if (!field.rules.some((rule) => rule.when.some((condition) => gone.has(condition.field_id)))) {
    return field;
  }
  const rules = field.rules
    .map((rule) => ({ ...rule, when: rule.when.filter((condition) => !gone.has(condition.field_id)) }))
    .filter((rule) => rule.when.length);
  return { ...field, rules };
}

export const removeFields =
  (ids: readonly string[]): Command =>
  (form) => {
    const gone = new Set(ids);
    const fields = form.fields.filter((field) => !gone.has(field.id));
    return fields.length === form.fields.length
      ? form
      : { ...form, fields: fields.map((field) => withoutSources(field, gone)) };
  };

/** The fields that have a condition about one of `ids` and are not among them. */
export function dependents(form: Form, ids: readonly string[]): Field[] {
  return form.fields.filter(
    (field) => !ids.includes(field.id) && field.rules.some((rule) => rule.when.some((c) => ids.includes(c.field_id)))
  );
}

/** Moves a field to the place of another one in the order of questions. */
export const moveField =
  (id: string, targetId: string): Command =>
  (form) => {
    const from = form.fields.findIndex((field) => field.id === id);
    const to = form.fields.findIndex((field) => field.id === targetId);
    if (from < 0 || to < 0 || from === to) {
      return form;
    }
    const fields = [...form.fields];
    fields.splice(to, 0, ...fields.splice(from, 1));
    return { ...form, fields };
  };

/** Types whose default is a typed text, which another of them can take over */
const TYPED: readonly FieldType[] = ["text", "number", "cells", "phone"];

function retypedPlaces(places: Place[], type: FieldType): Place[] {
  return places.map(({ option_id, cells, ...place }) => ({
    ...place,
    ...(hasOptions(type) && option_id ? { option_id } : {}),
    // The server writes 0 for a place without cells
    ...(type === "cells" ? { cells: cells || DEFAULT_CELLS } : {})
  }));
}

/** The field as another type: place, name and signer stay, settings the new type has not are dropped. */
export function retyped(field: Field, type: FieldType): Field {
  const fresh = newField(type, field.role_id, field.id);
  const keepsCheck = ["text", "cells"].includes(type) && ["text", "cells"].includes(field.type);
  const keepsDefault = TYPED.includes(type) && TYPED.includes(field.type);
  const { size, color, style, align } = field.look;
  return {
    ...fresh,
    name: field.name,
    translations: field.translations,
    hint: field.hint,
    rules: field.rules,
    required: type === "phone" || field.required,
    read_only: canBeReadOnly(type) && field.read_only,
    default: keepsDefault ? field.default : fresh.default,
    options: hasOptions(type) && hasOptions(field.type) ? field.options : fresh.options,
    check: keepsCheck ? field.check : fresh.check,
    look: hasTextLook(type) && hasTextLook(field.type) ? { ...fresh.look, size, color, style, align } : fresh.look,
    places: retypedPlaces(field.places, type)
  };
}

export const changeType =
  (id: string, type: FieldType): Command =>
  (form) =>
    mapFields(form, (field) => (field.id === id && field.type !== type ? retyped(field, type) : field));
