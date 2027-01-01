import { describe, expect, it } from "vitest";
import { sections, shownSections } from "../sections";
import { permissionsOf } from "@/utils/__tests__/permissions";

const user = (role: string, server_admin = false) => ({
  user: { id: "u1", first_name: "Ann", last_name: "Lee", email: "ann@example.com", locale: "en" },
  organization: { id: "o1", name: "Studio", role, personal: false, timezone: "UTC" },
  server_admin,
  permissions: permissionsOf(role, server_admin),
  mail_ready: true
});

const ids = (role: string, serverAdmin = false) =>
  sections(user(role, serverAdmin)).map(({ group, items }) => [group, items.map((item) => item.id)]);

const account = ["account", ["profile", "security"]];
const org = ["org", ["team", "brand", "emails", "documents", "webhooks", "api-keys", "embed", "exports"]];
const server = ["server", ["smtp", "sms", "storage", "geolocation"]];

describe("sections", () => {
  it.each([
    ["owner", [account, org]],
    ["admin", [account, org]],
    ["member", [account]],
    ["viewer", [account]]
  ])("of a %s", (role, expected) => {
    expect(ids(role)).toEqual(expected);
  });

  it("adds the server for its administrator, whatever the role", () => {
    expect(ids("member", true)).toEqual([account, server]);
    expect(ids("owner", true)).toEqual([account, org, server]);
  });

  it("leaves out a section that is not ready", () => {
    const shown = shownSections(user("owner")).flatMap((group) => group.items.map((item) => item.id));

    expect(shown).not.toContain("brand");
    expect(shown).toContain("emails");
  });

  it("leads to the members of the current organization", () => {
    expect(sections(user("owner"))[1].items[0].href).toBe("/organizations/o1");
  });
});
