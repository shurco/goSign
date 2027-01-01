/**
 * What the screens of teams offer. The server checks every right again: see
 * internal/authz/policy.go and canGiveRole in internal/handlers/api/members.go.
 */
import { can } from "@/utils/can";

export const ROLES = ["viewer", "member", "admin", "owner"] as const;
export type Role = (typeof ROLES)[number];

/** Roles that the user may give and take away. Only an owner does it with those of managers. */
export function grantableRoles(): readonly Role[] {
  if (can("admin.manage")) {
    return ROLES;
  }
  return can("member.manage") ? ["viewer", "member"] : [];
}

/** Whether to offer a change of the role of a member, and their removal. Nobody does it to themselves. */
export const canChange = (target: string, own: boolean): boolean =>
  !own && (grantableRoles() as readonly string[]).includes(target);

/** Roles of an invitation, also of one that is sent again. Nobody is invited as an owner. */
export const invitableRoles = (): Role[] => grantableRoles().filter((role) => role !== "owner");
