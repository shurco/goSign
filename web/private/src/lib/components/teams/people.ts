import type { OrganizationMember } from "@/models";

/** The name of a member, the address if there is none. */
export const memberName = (member: OrganizationMember): string =>
  [member.first_name, member.last_name].filter(Boolean).join(" ") || member.email || member.user_id;

/** What stands for an address under the ink line: the part before the @. */
export const mailbox = (email: string): string => email.split("@")[0];

/**
 * The addresses of a list with commas, semicolons, spaces or new lines. A repeat counts once,
 * without regard to case. The server tells which of them are not addresses.
 */
export function parseEmails(text: string): string[] {
  const seen = new Set<string>();
  return text.split(/[\s,;]+/).filter((email) => {
    const key = email.toLowerCase();
    if (!email || seen.has(key)) {
      return false;
    }
    seen.add(key);
    return true;
  });
}
