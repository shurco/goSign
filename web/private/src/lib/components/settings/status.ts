import { d, getLocale, SUPPORTED_LOCALES, t } from "@/i18n/index.svelte";
import type { Profile } from "@/models";
import type { Section } from "./sections";

/** What the overview tells about one section */
export interface Status {
  mark: "ok" | "warn" | "error" | "off";
  text: string;
}

/** A section with what is known about it: undefined while it loads, "failed" after a failure */
export type SectionState = Section & { status: Status | "failed" | undefined };

interface Source {
  /** What to ask the server for. Not set: the profile is enough. */
  path?: string;
  /** The answer is a list: every part of it is read */
  list?: boolean;
  /** `data` is the `data` of the answer to `path` */
  read(data: any, user: Profile): Status;
}

const status = (mark: Status["mark"], key: string, params?: Record<string, unknown>): Status => ({
  mark,
  text: t(`prefs.status.${key}`, params)
});

/** "2 of 3 active", for a list of things that can be switched off */
function active(list: { enabled: boolean }[] | null | undefined): Status {
  if (!list?.length) {
    return status("off", "none");
  }
  return status("ok", "active", { active: list.filter((item) => item.enabled).length, total: list.length });
}

const SERVER = "/server/settings";

export const STATUSES: Record<string, Source> = {
  profile: {
    read: (_, { user }) => ({
      mark: "ok",
      text: [`${user.first_name} ${user.last_name}`.trim(), SUPPORTED_LOCALES[getLocale()]].filter(Boolean).join(", ")
    })
  },
  security: { read: (_, { user }) => status("ok", user.has_password === false ? "noPassword" : "password") },
  team: {
    path: "/members",
    // Alone in the organization is a step that is still to do
    read: ({ members }) => status(members.length > 1 ? "ok" : "off", "people", { count: members.length })
  },
  brand: {
    path: "/settings/branding",
    read: ({ logo_file_id }) => (logo_file_id ? status("ok", "logoSet") : status("warn", "noLogo"))
  },
  emails: {
    path: "/settings/email/templates",
    read: ({ templates }) =>
      status("ok", "ownTexts", { count: (templates ?? []).filter((template: any) => template.custom).length })
  },
  documents: {
    path: "/settings/documents",
    read: ({ expire_days }) => ({
      mark: "ok",
      text: expire_days ? t("reminders.status", { count: expire_days }) : t("reminders.statusNone")
    })
  },
  webhooks: { path: "/settings/webhooks", list: true, read: ({ items }) => active(items) },
  "api-keys": { path: "/settings/api", list: true, read: ({ items }) => active(items) },
  embed: {
    path: "/settings/embed",
    read: ({ origins }) =>
      origins.length
        ? { mark: "ok", text: t("embed.status", { count: origins.length }) }
        : { mark: "off", text: t("embed.statusNone") }
  },
  exports: {
    path: "/exports",
    list: true,
    read: ({ items }) => {
      const count = items.filter((item: { state: string }) => item.state === "ready").length;
      return count ? { mark: "ok", text: t("exports.status", { count }) } : status("off", "none");
    }
  },
  // The page of the first steps asks for the state itself: the check of the server writes a file
  start: { read: () => status("off", "steps") },
  registration: {
    path: `${SERVER}/registration`,
    read: ({ mode }) => (mode === "open" ? status("warn", "registrationOpen") : status("ok", "byInvitation"))
  },
  oidc: {
    path: `${SERVER}/oidc`,
    // The host of the provider says which one it is
    read: ({ issuer }) => (issuer ? { mark: "ok", text: new URL(issuer).host } : status("off", "off"))
  },
  smtp: {
    path: SERVER,
    read: ({ email }) =>
      email?.smtp_host && email.from_email ? { mark: "ok", text: email.smtp_host } : status("error", "notConfigured")
  },
  sms: {
    path: SERVER,
    read: ({ sms }) => {
      if (!sms?.twilio_enabled) {
        return status("off", "off");
      }
      return sms.twilio_from_number ? { mark: "ok", text: sms.twilio_from_number } : status("warn", "noNumber");
    }
  },
  storage: {
    path: SERVER,
    read: ({ storage }) => {
      if (storage?.provider !== "s3") {
        return status("ok", "disk");
      }
      return storage.bucket && storage.secret_access_key_set
        ? { mark: "ok", text: "Amazon S3" }
        : status("warn", "s3Incomplete");
    }
  },
  geolocation: {
    path: SERVER,
    read: ({ geolocation }) =>
      geolocation?.last_updated_at
        ? status("ok", "geoUpdated", { date: d(geolocation.last_updated_at) })
        : status("off", "geoNever")
  }
};
