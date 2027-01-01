import type { Profile } from "@/models";
import type { Permission } from "@/utils/can";

export type SectionGroup = "account" | "org" | "server";

export interface Section {
  /** Name of the page under /settings and of its texts, `prefs.sections.<id>` */
  id: string;
  href: string;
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
  start: "server.manage",
  registration: "server.manage",
  oidc: "server.manage",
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
  const section = (id: string, href = `/settings/${id}`): Section => ({ id, href });

  const list: SectionList[] = [
    { group: "account", items: [section("profile"), section("security")] },
    {
      group: "org",
      items: [
        section("team", `/organizations/${organization.id}`),
        section("brand"),
        section("emails"),
        section("documents"),
        section("webhooks"),
        section("api-keys"),
        section("embed"),
        section("exports")
      ]
    },
    {
      group: "server",
      items: [
        section("start", "/start"),
        ...["registration", "oidc", "smtp", "sms", "storage", "geolocation"].map((id) => section(id))
      ]
    }
  ];
  const allowed = ({ id }: Section) => !NEEDS[id] || permissions.includes(NEEDS[id]);
  return list.map(({ group, items }) => ({ group, items: items.filter(allowed) })).filter(({ items }) => items.length);
}
