import type { Profile } from "@/models";
import type { Permission } from "@/utils/can";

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

/** The right that opens a section. Without an entry it is the own section of the user. */
export const NEEDS: Record<string, Permission> = {
  team: "member.manage",
  brand: "brand.manage",
  emails: "mail_template.manage",
  documents: "org.update",
  webhooks: "webhook.manage",
  "api-keys": "api_key.manage",
  embed: "embed.manage",
  exports: "export.manage",
  smtp: "server.manage",
  sms: "server.manage",
  storage: "server.manage",
  geolocation: "server.manage"
};

/**
 * The sections of the settings that a user may open, by the rights that /users/me lists. A group
 * without such a section is left out. The server checks every right again, this only decides what
 * is shown.
 */
export function sections({ organization, permissions }: Profile): SectionList[] {
  const ready = (id: string, href = `/settings/${id}`): Section => ({ id, href, ready: true });

  const list: SectionList[] = [
    { group: "account", items: [ready("profile"), ready("security")] },
    {
      group: "org",
      items: [
        ready("team", `/organizations/${organization.id}`),
        // Hidden until the brand reaches the emails and the signing page
        { id: "brand", href: "/settings/brand", ready: false },
        ready("emails"),
        ready("documents"),
        ready("webhooks"),
        ready("api-keys"),
        ready("embed"),
        ready("exports")
      ]
    },
    { group: "server", items: ["smtp", "sms", "storage", "geolocation"].map((id) => ready(id)) }
  ];
  const allowed = ({ id }: Section) => !NEEDS[id] || permissions.includes(NEEDS[id]);
  return list.map(({ group, items }) => ({ group, items: items.filter(allowed) })).filter(({ items }) => items.length);
}

/** The groups and sections to show. A group without a section to show is left out. */
export function shownSections(user: Profile): SectionList[] {
  return sections(user)
    .map(({ group, items }) => ({ group, items: items.filter((item) => item.ready) }))
    .filter(({ items }) => items.length);
}
