/** What the tests of the settings need of the server: the profile and the answers by path. */
import { flushSync } from "svelte";

export const profile = (role = "owner", server_admin = false) => ({
  user: { id: "u1", first_name: "Ann", last_name: "Lee", email: "ann@example.com", locale: "en" },
  organization: { id: "o1", name: "Studio", role, personal: false },
  server_admin
});

export const answers = (members = 1): Record<string, unknown> => ({
  "/members": { members: Array.from({ length: members }, (_, i) => ({ id: `m${i}` })) },
  "/settings/email/templates": { templates: [{ custom: true }, { custom: false }] },
  "/settings/webhooks": { items: [{ enabled: true }, { enabled: false }] },
  "/settings/api": [],
  "/server/settings": {
    email: { smtp_host: "mail.example.com", from_email: "a@example.com" },
    sms: { twilio_enabled: false },
    storage: { provider: "local" },
    geolocation: { last_updated_at: "" }
  }
});

export async function settle(): Promise<void> {
  await new Promise((resolve) => setTimeout(resolve));
  flushSync();
}
