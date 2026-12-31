// Names of fields and signers as the user and the signer read them.
import { t } from "@/i18n/index.svelte";
import type { Field, Form } from "./form";

export const NAME_LIMIT = 100;

/** A name is one line of at most 100 characters. */
export function cleanName(name: string): string {
  return name.replace(/[\r\n\u2028\u2029]+/g, " ").slice(0, NAME_LIMIT);
}

/** The name of a field. Without one it is the type and the number among the fields of this type. */
export function displayName(field: Field, form: Form): string {
  if (field.name.trim()) {
    return field.name;
  }
  const sameType = form.fields.filter((other) => other.type === field.type);
  const number = sameType.findIndex((other) => other.id === field.id) + 1;
  return `${t(`layout.types.${field.type}`)} ${number || sameType.length + 1}`;
}

/** "Name" becomes "Name 2", "Name 2" becomes "Name 3". An empty name stays empty. */
export function copyName(name: string): string {
  if (!name.trim()) {
    return "";
  }
  const [, base, number] = /^(.*?)(?: (\d+))?$/s.exec(name)!;
  const suffix = ` ${number ? Number(number) + 1 : 2}`;
  return base.slice(0, NAME_LIMIT - suffix.length) + suffix;
}

/** Ids of the fields whose name another field has too. */
export function repeatedNames(form: Form): Set<string> {
  const byName = new Map<string, string[]>();
  for (const field of form.fields) {
    const name = displayName(field, form);
    byName.set(name, [...(byName.get(name) ?? []), field.id]);
  }
  return new Set([...byName.values()].filter((ids) => ids.length > 1).flat());
}
