import { describe, expect, it } from "vitest";
import { sections } from "../sections";
import { permissionsOf } from "@/utils/__tests__/permissions";

const user = (role: string, server_admin = false) => ({
  user: {
    id: "u1",
    first_name: "Ann",
    last_name: "Lee",
    email: "ann@example.com",
    locale: "en",
    two_factor: false,
    recovery_codes_left: 0,
    has_password: true
  },
  organization: { id: "o1", name: "Studio", role, personal: false, timezone: "UTC" },
  server_admin,
  permissions: permissionsOf(role, server_admin),
  mail_ready: true
});

const ids = (role: string, serverAdmin = false) =>
  sections(user(role, serverAdmin)).map(({ group, items }) => [group, items.map((item) => item.id)]);

const account = ["account", ["profile", "security"]];
const org = ["org", ["team", "brand", "emails", "documents", "webhooks", "api-keys", "embed", "exports"]];
const server = ["server", ["start", "registration", "oidc", "smtp", "sms", "storage", "geolocation"]];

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

  it("leads to the members of the current organization", () => {
    expect(sections(user("owner"))[1].items[0].href).toBe("/organizations/o1");
  });
});
