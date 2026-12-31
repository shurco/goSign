// Commands over the options of a field. A condition compares with the label of an option, so a
// renamed option takes the conditions about it along.
import type { Condition, Field, Form, Option } from "../form";
import { mapFields, updateField, type Command } from "./fields";
import { newOption } from "./factory";

export const OPTION_LIMIT = 500;

function renameInRules(field: Field, sourceId: string, from: string, to: string): Field {
  const about = (c: Condition) => c.field_id === sourceId && c.value === from;
  if (!field.rules.some((rule) => rule.when.some(about))) {
    return field;
  }
  const rules = field.rules.map((rule) => ({
    ...rule,
    when: rule.when.map((c) => (about(c) ? { ...c, value: to } : c))
  }));
  return { ...field, rules };
}

/** Renames an option in the field, its default and the conditions of other fields. */
export const renameOption =
  (fieldId: string, optionId: string, label: string): Command =>
  (form) => {
    const source = form.fields.find((field) => field.id === fieldId);
    const old = source?.options.find((option) => option.id === optionId)?.label;
    if (!source || old === undefined || old === label) {
      return form;
    }
    const options = source.options.map((option) => (option.id === optionId ? { ...option, label } : option));
    const rename = (value: unknown) => (value === old ? label : value);
    const fallback = Array.isArray(source.default) ? source.default.map(rename) : rename(source.default);
    const renamed = updateField(fieldId, { options, default: fallback })(form);
    // Another option with the same label keeps the conditions, and an empty label cannot be told apart
    const shared = source.options.some((option) => option.id !== optionId && option.label === old);
    return !old || !label || shared
      ? renamed
      : mapFields(renamed, (field) => renameInRules(field, fieldId, old, label));
  };

/** A removed option leaves the default and the places of its own. */
function setOptions(form: Form, field: Field, options: Option[]): Form {
  const ids = new Set(options.map((option) => option.id));
  const labels = new Set(options.map((option) => option.label));
  const chosen = field.default;
  return updateField(field.id, {
    options,
    default: Array.isArray(chosen)
      ? chosen.filter((label) => labels.has(label))
      : labels.has(chosen as string)
        ? chosen
        : "",
    places: field.places.filter((place) => !place.option_id || ids.has(place.option_id))
  })(form);
}

function withField(fieldId: string, change: (form: Form, field: Field) => Form): Command {
  return (form) => {
    const field = form.fields.find((candidate) => candidate.id === fieldId);
    return field ? change(form, field) : form;
  };
}

/** Adds options after the given one, or at the end. */
export const addOptions = (fieldId: string, labels: string[], afterId?: string): Command =>
  withField(fieldId, (form, field) => {
    const at = field.options.findIndex((option) => option.id === afterId) + 1 || field.options.length;
    const added = labels.slice(0, OPTION_LIMIT - field.options.length).map(newOption);
    return added.length ? updateField(fieldId, { options: field.options.toSpliced(at, 0, ...added) })(form) : form;
  });

export const removeOption = (fieldId: string, optionId: string): Command =>
  withField(fieldId, (form, field) =>
    field.options.length > 1
      ? setOptions(
          form,
          field,
          field.options.filter((option) => option.id !== optionId)
        )
      : form
  );

export const moveOption = (fieldId: string, optionId: string, shift: -1 | 1): Command =>
  withField(fieldId, (form, field) => {
    const from = field.options.findIndex((option) => option.id === optionId);
    const to = from + shift;
    if (from < 0 || to < 0 || to >= field.options.length) {
      return form;
    }
    const options = [...field.options];
    [options[from], options[to]] = [options[to], options[from]];
    return updateField(fieldId, { options })(form);
  });
