// The table of rights as the screens show it, by internal/authz/policy.go and canGiveRole of the server.
import { flushSync, mount, unmount } from "svelte";
import { afterEach, describe, expect, it } from "vitest";
import { useCurrentUser } from "@/composables/useCurrentUser.svelte";
import type { OrganizationInvitation, OrganizationMember, Profile } from "@/models";
import { permissionsOf } from "@/utils/__tests__/permissions";
import InvitationRow from "../InvitationRow.svelte";
import MemberRow from "../MemberRow.svelte";

let component: ReturnType<typeof mount> | undefined;

afterEach(() => {
  if (component) {
    unmount(component);
    component = undefined;
  }
  document.body.innerHTML = "";
});

const roles = () => [...document.querySelectorAll("option")].map((option) => option.value);
const buttons = () => [...document.querySelectorAll("button")].map((button) => button.textContent!.trim());

const signIn = (role: string): void => useCurrentUser().keep({ permissions: permissionsOf(role) } as Profile);

function member(actor: string, role: string, own = false): void {
  signIn(actor);
  component = mount(MemberRow, {
    target: document.body,
    props: {
      member: { id: "m1", user_id: "u1", role, email: "bob@x.test" } as OrganizationMember,
      own,
      onrole: async () => true,
      onremove: () => {}
    }
  });
  flushSync();
}

const all = ["viewer", "member", "admin", "owner"];
const lower = ["viewer", "member"];

// actor, role of the other member, the roles that are offered. Nothing means no select and no removal.
it.each([
  ["viewer", "viewer", []],
  ["viewer", "member", []],
  ["viewer", "admin", []],
  ["viewer", "owner", []],
  ["member", "viewer", []],
  ["member", "member", []],
  ["member", "admin", []],
  ["member", "owner", []],
  ["admin", "viewer", lower],
  ["admin", "member", lower],
  ["admin", "admin", []],
  ["admin", "owner", []],
  ["owner", "viewer", all],
  ["owner", "member", all],
  ["owner", "admin", all],
  ["owner", "owner", all]
])("a %s who sees a %s is offered %j", (actor, role, offered) => {
  member(actor, role);

  expect(roles()).toEqual(offered);
  expect(buttons()).toEqual(offered.length ? ["Remove"] : []);
});

it.each(all)("a %s changes nothing of their own", (actor) => {
  member(actor, actor, true);

  expect(roles()).toEqual([]);
  expect(buttons()).toEqual([]);
  expect(document.body.textContent).toContain("(you)");
});

describe("invitations", () => {
  it.each([
    ["admin", "viewer", ["Send again", "Revoke"]],
    ["admin", "member", ["Send again", "Revoke"]],
    ["admin", "admin", ["Revoke"]],
    ["owner", "viewer", ["Send again", "Revoke"]],
    ["owner", "member", ["Send again", "Revoke"]],
    ["owner", "admin", ["Send again", "Revoke"]]
  ])("a %s with the invitation of a %s gets %j", (actor, role, offered) => {
    signIn(actor);
    component = mount(InvitationRow, {
      target: document.body,
      props: {
        invitation: { id: "i1", email: "new@x.test", role, expires_at: "2027-01-07" } as OrganizationInvitation,
        onresend: async () => {},
        onrevoke: () => {}
      }
    });
    flushSync();

    expect(buttons()).toEqual(offered);
  });
});
