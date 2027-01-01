/** What the tests of the settings need of the server: the profile and the answers by path. */
import { flushSync } from "svelte";
import { permissionsOf } from "@/utils/__tests__/permissions";

export const profile = (role = "owner", server_admin = false) => ({
  user: { id: "u1", first_name: "Ann", last_name: "Lee", email: "ann@example.com", locale: "en" },
  organization: { id: "o1", name: "Studio", role, personal: false },
  server_admin,
  permissions: permissionsOf(role, server_admin)
});

export const answers = (members = 1): Record<string, unknown> => ({
  "/members": { members: Array.from({ length: members }, (_, i) => ({ id: `m${i}` })) },
  "/settings/branding": { logo_file_id: "f1" },
  "/settings/email/templates": { templates: [{ custom: true }, { custom: false }] },
  "/settings/webhooks": { items: [{ enabled: true }, { enabled: false }] },
  "/settings/api": { items: [] },
  "/settings/embed": { origins: [] },
  "/exports": { items: [] },
  "/settings/documents": { expire_days: 30, reminder_days: [3, 7] },
  "/server/settings/oidc": { issuer: "" },
  "/server/settings/registration": { mode: "invite" },
  "/server/settings": {
    email: { smtp_host: "mail.example.com", from_email: "a@example.com" },
    sms: { twilio_enabled: false },
    storage: { provider: "local" },
    geolocation: { last_updated_at: "" }
  }
});

/** The form of a page. The question about unsaved input is a form too, in a window that is closed. */
export const pageForm = () => document.querySelector<HTMLFormElement>("form:not(dialog form)");

export async function settle(): Promise<void> {
  await new Promise((resolve) => setTimeout(resolve));
  flushSync();
}
