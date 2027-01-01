import { useCurrentUser } from "@/composables/useCurrentUser.svelte";

/** The actions of internal/authz/policy.go. /users/me lists those of the user. */
export type Permission =
  | "admin.manage"
  | "api_key.manage"
  | "batch.write"
  | "brand.manage"
  | "document.read"
  | "document.write"
  | "embed.manage"
  | "export.manage"
  | "mail_template.manage"
  | "member.manage"
  | "member.read"
  | "org.delete"
  | "org.read"
  | "org.transfer"
  | "org.update"
  | "profile.manage"
  | "server.manage"
  | "signing_key.manage"
  | "template.read"
  | "template.write"
  | "webhook.manage";

/**
 * Whether to offer the action. False until the profile is here. It only decides what is shown: the
 * server checks every right again. Reactive, so it can stand in `$derived` and in markup.
 */
export const can = (action: Permission): boolean => useCurrentUser().profile?.permissions.includes(action) ?? false;
