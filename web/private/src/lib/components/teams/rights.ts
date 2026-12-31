/**
 * What the screens of teams offer to a role. The server checks every right again: see
 * internal/authz/policy.go and canGiveRole in internal/handlers/api/members.go.
 */
export const ROLES = ["viewer", "member", "admin", "owner"] as const;
export type Role = (typeof ROLES)[number];

/** Administrators and owners manage the members and change the organization. */
export const isManager = (role: string): boolean => role === "admin" || role === "owner";

/** Roles that a person may give and take away. Only an owner does it with those of managers. */
export function grantableRoles(actor: string): readonly Role[] {
  if (!isManager(actor)) {
    return [];
  }
  return actor === "owner" ? ROLES : ["viewer", "member"];
}

/** Whether to offer a change of the role of a member, and their removal. Nobody does it to themselves. */
export const canChange = (actor: string, target: string, own: boolean): boolean =>
  !own && (grantableRoles(actor) as readonly string[]).includes(target);

/** Roles of an invitation, also of one that is sent again. Nobody is invited as an owner. */
export const invitableRoles = (actor: string): Role[] => grantableRoles(actor).filter((role) => role !== "owner");
