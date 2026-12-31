import { OrganizationRoleAdmin, OrganizationRoleOwner, type Profile } from "@/models";

export type SectionGroup = "account" | "org" | "server";

export interface Section {
  /** Name of the page under /settings and of its texts, `prefs.sections.<id>` */
  id: string;
  href: string;
  /** False hides the section everywhere */
  ready: boolean;
}

export interface SectionList {
  group: SectionGroup;
  items: Section[];
}

/**
 * The sections of the settings that a user may open. The server checks every right again, this
 * only decides what is shown. A server section is for administrators of the server, a section of
 * the organization for its owners and administrators.
 */
export function sections({ organization, server_admin }: Profile): SectionList[] {
  const manages = organization.role === OrganizationRoleOwner || organization.role === OrganizationRoleAdmin;
  const ready = (id: string, href = `/settings/${id}`): Section => ({ id, href, ready: true });

  const list: SectionList[] = [{ group: "account", items: [ready("profile"), ready("security")] }];
  if (manages) {
    list.push({
      group: "org",
      items: [
        ready("team", `/organizations/${organization.id}`),
        // Hidden until the brand reaches the emails and the signing page
        { id: "brand", href: "/settings/brand", ready: false },
        // The pages of the old design, until the new ones replace them
        ready("emails", "/settings/email/templates"),
        ready("webhooks"),
        ready("api-keys")
      ]
    });
  }
  if (server_admin) {
    list.push({
      group: "server",
      items: ["smtp", "sms", "storage", "geolocation"].map((id) => ready(id, `/admin/settings/${id}`))
    });
  }
  return list;
}

/** The groups and sections to show. A group without a section to show is left out. */
export function shownSections(user: Profile): SectionList[] {
  return sections(user)
    .map(({ group, items }) => ({ group, items: items.filter((item) => item.ready) }))
    .filter(({ items }) => items.length);
}
