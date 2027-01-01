// Commands over the signers of a form.
import { t } from "@/i18n/index.svelte";
import type { Form, Role } from "../form";
import { removeFields, type Command } from "./fields";
import { newId } from "./factory";

export const ROLE_LIMIT = 10;

export function newRole(number: number, id = newId()): Role {
  return { id, name: t("layout.signerNumber", { number }) };
}

/** A name of its own: "Signer 3", or the next number that no signer has. */
export function nextRole(form: Form, id = newId()): Role {
  const names = new Set(form.roles.map((role) => role.name));
  let number = form.roles.length + 1;
  while (names.has(newRole(number).name)) {
    number++;
  }
  return newRole(number, id);
}

/** The server gives the signer of an imported form no name: the screens name them. */
export const namedRoles = (roles: Role[]): Role[] =>
  roles.every((role) => role.name) ? roles : roles.map((role, i) => (role.name ? role : newRole(i + 1, role.id)));

export const addRole =
  (role: Role): Command =>
  (form) =>
    form.roles.length < ROLE_LIMIT ? { ...form, roles: [...form.roles, role] } : form;

export const renameRole =
  (id: string, name: string): Command =>
  (form) => ({ ...form, roles: form.roles.map((role) => (role.id === id ? { ...role, name } : role)) });

export const moveRole =
  (id: string, shift: -1 | 1): Command =>
  (form) => {
    const from = form.roles.findIndex((role) => role.id === id);
    const to = from + shift;
    if (from < 0 || to < 0 || to >= form.roles.length) {
      return form;
    }
    const roles = [...form.roles];
    [roles[from], roles[to]] = [roles[to], roles[from]];
    return { ...form, roles };
  };

/** A signer leaves with their fields. The last one stays. */
export const removeRole =
  (id: string): Command =>
  (form) => {
    if (form.roles.length < 2 || !form.roles.some((role) => role.id === id)) {
      return form;
    }
    const own = form.fields.filter((field) => field.role_id === id).map((field) => field.id);
    return { ...removeFields(own)(form), roles: form.roles.filter((role) => role.id !== id) };
  };
