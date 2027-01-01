/**
 * The list of the first steps: what the server says about each one. Nothing is kept in the browser,
 * so a skipped step is not remembered.
 */
import { t } from "@/i18n/index.svelte";
import type { BrandSettings, Profile } from "@/models";
import { apiGet } from "@/services/api";
import type { Permission } from "@/utils/can";

const STEPS = ["mail", "address", "brand", "team", "document"] as const;
export type StepId = (typeof STEPS)[number];

/** The right that a step needs besides the one of the page */
const NEEDS: Partial<Record<StepId, Permission>> = {
  brand: "brand.manage",
  team: "member.manage",
  document: "document.write"
};

export const stepsFor = ({ permissions }: Profile): StepId[] =>
  STEPS.filter((id) => !NEEDS[id] || permissions.includes(NEEDS[id]));

export const CHECKS = ["database", "redis", "storage", "worker", "smtp", "signing_key", "address", "clock"] as const;

export interface Check {
  status: "ok" | "warning" | "error";
  code?: string;
}

export type ServerStatus = Record<(typeof CHECKS)[number], Check> & { app_url: string };

export interface Facts {
  status: ServerStatus;
  mail: { smtp_host: string; smtp_port: string; from_email: string };
  brand: { branding: BrandSettings; organization_name: string; logo_file_id?: string };
  team: { members: number; invitations: number };
  /** Documents of the organization that have been sent */
  sent: number;
}

const get = async <T>(path: string): Promise<T> => (await apiGet<T>(path)).data;

export const LOADERS: { [Key in keyof Facts]: () => Promise<Facts[Key]> } = {
  status: () => get("/server/status"),
  mail: async () => (await get<{ email: Facts["mail"] }>("/server/settings")).email,
  brand: () => get("/settings/branding"),
  team: async () => {
    const [{ members }, { invitations }] = await Promise.all([
      get<{ members: unknown[] | null }>("/members"),
      get<{ invitations: unknown[] | null }>("/members/invitations")
    ]);
    return { members: members?.length ?? 0, invitations: invitations?.length ?? 0 };
  },
  sent: async () => {
    const { counts } = await get<{ counts: Record<string, number> }>("/documents?limit=1");
    // A document that has left the drafts is on somebody's turn or in the archive
    return counts.mine + counts.others + counts.archive;
  }
};

/** What each step is read from */
export const SOURCE: Record<StepId, keyof Facts> = {
  mail: "mail",
  address: "status",
  brand: "brand",
  team: "team",
  document: "sent"
};

/** Absent while it loads, null after a failure */
export type Answers = { [Key in keyof Facts]?: Facts[Key] | null };

export interface StepState {
  done: boolean;
  /** The second line of the row */
  text: string;
}

const done = (key: string, params?: Record<string, unknown>): StepState => ({
  done: true,
  text: t(key, params)
});
const todo = (key: string): StepState => ({ done: false, text: t(key) });

const READ: { [Id in StepId]: (facts: any, answers: Answers) => StepState } = {
  // Done when the mail server answers the server, not when its fields are filled in
  mail: ({ smtp_host, smtp_port }: Facts["mail"], { status }) =>
    status?.smtp.status === "ok"
      ? done("setup.steps.mail.done", { host: smtp_host, port: smtp_port || "587" })
      : todo("setup.steps.mail.todo"),
  address: ({ app_url, address }: ServerStatus) => ({ done: address.status === "ok", text: app_url }),
  brand: ({ branding, organization_name, logo_file_id }: Facts["brand"]) => {
    const name = branding.name || organization_name;
    if (logo_file_id) {
      return done("setup.steps.brand.withLogo", { name });
    }
    return branding.name || branding.color ? done("setup.steps.brand.done", { name }) : todo("setup.steps.brand.todo");
  },
  team: ({ members, invitations }: Facts["team"]) => {
    if (invitations) {
      return done("setup.steps.team.invited", { count: invitations });
    }
    return members > 1 ? done("setup.steps.team.people", { count: members }) : todo("setup.steps.team.todo");
  },
  document: (sent: Facts["sent"]) => (sent ? done("setup.steps.document.done") : todo("setup.steps.document.todo"))
};

export function stepState(id: StepId, answers: Answers): StepState {
  const answer = answers[SOURCE[id]];
  if (answer === undefined) {
    return { done: false, text: "" };
  }
  return answer === null ? { done: false, text: t("prefs.loadFailed") } : READ[id](answer, answers);
}
