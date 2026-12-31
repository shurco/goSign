// The keyboard and the autofill of a text field, told by what the field checks.
import type { Field } from "@/editor/form";

export interface Keyboard {
  inputmode?: "email" | "numeric" | "tel";
  autocomplete?: "email" | "tel" | "name";
}

/** A pattern that lets only digits through, like ^\d{10}$ or [0-9]+ */
const DIGITS = /^\^?((\\d|\[0-9\])(\{\d+(,\d*)?\}|[+*?])?)+\$?$/;
const NAME = /name|имя|фио|nom\b|nombre|nome/i;

export function keyboardFor(field: Field): Keyboard {
  if (field.type === "phone") {
    return { inputmode: "tel", autocomplete: "tel" };
  }
  const { pattern } = field.check;
  if (pattern.includes("@")) {
    return { inputmode: "email", autocomplete: "email" };
  }
  if (DIGITS.test(pattern)) {
    return { inputmode: "numeric" };
  }
  return NAME.test(field.name) ? { autocomplete: "name" } : {};
}
