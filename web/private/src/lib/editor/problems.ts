// What the server would refuse to send, told at the field before. The codes are those of
// internal/docform/check.go.
import { isAnswer, valuePasses } from "./checks";
import { hasOptions, type Field } from "./form";

export type Problem =
  | "field_without_place"
  | "field_without_options"
  | "repeated_option"
  | "option_without_place"
  | "field_without_cells"
  | "invalid_limits"
  | "invalid_default"
  | "read_only_without_value";

function optionProblems(field: Field): Problem[] {
  if (!hasOptions(field.type)) {
    return [];
  }
  const labels = field.options.map((option) => option.label.trim());
  const marked = new Set(field.places.map((place) => place.option_id));
  // A place without an option prints the answer as a text, so no option is lost
  const perOption = field.places.length > 0 && !marked.has(undefined) && !marked.has("");
  const problems: (Problem | false)[] = [
    (!labels.length || labels.includes("")) && "field_without_options",
    new Set(labels).size < labels.length && "repeated_option",
    perOption && field.options.some((option) => !marked.has(option.id)) && "option_without_place"
  ];
  return problems.filter((problem): problem is Problem => !!problem);
}

export function problemsOf(field: Field): Problem[] {
  const { min, max } = field.check;
  const readOnlyEmpty = field.read_only && field.required && !isAnswer(field.default);
  const problems: (Problem | false)[] = [
    field.type !== "file" && !field.places.length && "field_without_place",
    ...optionProblems(field),
    field.type === "cells" && field.places.some((place) => !place.cells) && "field_without_cells",
    min !== null && max !== null && min > max && "invalid_limits",
    !valuePasses(field, field.default) && "invalid_default",
    readOnlyEmpty && "read_only_without_value"
  ];
  return problems.filter((problem): problem is Problem => !!problem);
}
