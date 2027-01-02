import { afterEach, expect, it } from "vitest";
import { useCurrentUser } from "@/composables/useCurrentUser.svelte";
import type { Profile } from "@/models";
import { can } from "../can";
import { permissionsOf } from "./permissions";

const signIn = (role: string, serverAdmin = false): void =>
  useCurrentUser().keep({
    organization: { id: "o1", role },
    permissions: permissionsOf(role, serverAdmin)
  } as unknown as Profile);

afterEach(() => {
  window.dispatchEvent(new CustomEvent("firmisto:clear-admin-cache"));
});

it("offers nothing before the profile is here", () => {
  expect(can("document.read")).toBe(false);
});

it("offers what the server lists and nothing else", () => {
  signIn("viewer");

  expect(can("document.read")).toBe(true);
  expect(can("document.write")).toBe(false);
  expect(can("batch.write")).toBe(false);
  expect(can("server.manage")).toBe(false);
});

it("reads the list, not the role", () => {
  useCurrentUser().keep({ organization: { role: "viewer" }, permissions: ["batch.write"] } as unknown as Profile);

  expect(can("batch.write")).toBe(true);
});

it("follows a new profile", () => {
  signIn("member");
  const offered = $derived(can("member.manage"));
  expect(offered).toBe(false);

  signIn("admin", true);

  expect(offered).toBe(true);
  expect(can("server.manage")).toBe(true);
});
