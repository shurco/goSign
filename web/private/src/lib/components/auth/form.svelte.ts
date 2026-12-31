import { tick } from "svelte";
import { t } from "@/i18n/index.svelte";

/** Returns the key of the text that tells what is wrong, "" for a good value */
type Rule = (value: string, values: Record<string, string>) => string;

export const required =
  (message: string): Rule =>
  (value) =>
    value.trim() ? "" : message;

export const email: Rule = (value) => (/^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(value) ? "" : "account.emailInvalid");

/** The server takes 8 characters at least and, because of bcrypt, 72 bytes at most */
export const newPassword: Rule = (value) => {
  if ([...value].length < 8) {
    return "account.passwordShort";
  }
  return new TextEncoder().encode(value).length > 72 ? "account.passwordLong" : "";
};

export const sameAs =
  (field: string): Rule =>
  (value, values) =>
    value && value === values[field] ? "" : "account.passwordsDiffer";

/**
 * Values of a form and what is wrong with them. A field is checked when it is left, not on every
 * key, and an empty one only when the form is sent.
 */
export function createForm<Name extends string>(
  rules: Record<Name, Rule>,
  initial: Partial<Record<Name, string>> = {}
) {
  const names = Object.keys(rules) as Name[];
  const values = $state(Object.fromEntries(names.map((name) => [name, initial[name] ?? ""])) as Record<Name, string>);
  const checked = $state({} as Partial<Record<Name, boolean>>);
  const wrong = (name: Name): string => rules[name](values[name], values);

  return {
    values,
    good: (name: Name): boolean => !wrong(name),
    error(name: Name): string {
      const key = checked[name] ? wrong(name) : "";
      return key ? t(key) : "";
    },
    blur(name: Name): void {
      if (values[name]) {
        checked[name] = true;
      }
    },
    /** Empties a field and forgets that it was wrong */
    clear(name: Name): void {
      values[name] = "";
      checked[name] = false;
    },
    /**
     * Keeps the browser from sending the form itself.
     * @returns false if a field is wrong; the first such field gets the focus
     */
    async submit(event: SubmitEvent): Promise<boolean> {
      event.preventDefault();
      const element = event.currentTarget as HTMLFormElement;
      for (const name of names) {
        checked[name] = true;
      }
      if (names.every((name) => !wrong(name))) {
        return true;
      }
      await tick();
      element.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus();
      return false;
    }
  };
}
