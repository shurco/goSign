/** What /users/me lists for a role, as internal/authz/policy.go does it. For the tests of screens. */
import type { Permission } from "../can";

const viewer: Permission[] = ["document.read", "member.read", "org.read", "profile.manage", "template.read"];
const member: Permission[] = [...viewer, "batch.write", "document.write", "template.write"];
const admin: Permission[] = [
  ...member,
  "api_key.manage",
  "brand.manage",
  "embed.manage",
  "export.manage",
  "mail_template.manage",
  "member.manage",
  "org.update",
  "signing_key.manage",
  "webhook.manage"
];
const owner: Permission[] = [...admin, "admin.manage", "org.delete", "org.transfer"];
const ROLES: Record<string, Permission[]> = { viewer, member, admin, owner };

export const permissionsOf = (role: string, serverAdmin = false): Permission[] => [
  ...ROLES[role],
  ...(serverAdmin ? (["server.manage"] as const) : [])
];
