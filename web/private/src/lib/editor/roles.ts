// The colour of a signer. Red has white text, the other three have ink on them.
import type { Form } from "./form";

export const ROLE_TONES = ["red", "lilac", "yellow", "mint"] as const;

export type RoleTone = (typeof ROLE_TONES)[number];

export function roleTone(form: Pick<Form, "roles">, roleId: string): RoleTone {
  const index = form.roles.findIndex((role) => role.id === roleId);
  return ROLE_TONES[Math.max(index, 0) % ROLE_TONES.length];
}

/** The number in the dot. From the fifth signer on the colours repeat, so all of them get one. */
export function roleNumber(form: Form, roleId: string): string {
  const index = form.roles.findIndex((role) => role.id === roleId);
  return form.roles.length > ROLE_TONES.length ? String(index + 1) : "";
}
