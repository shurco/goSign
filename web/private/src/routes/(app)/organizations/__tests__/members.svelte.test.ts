import { flushSync } from "svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { shellScreen } from "@/composables/useShell.svelte";
import { ApiError } from "@/services/api";
import { bar, dismiss, flush, hold, undo } from "@/ui/toast.svelte";
import Members from "../[id]/+page.svelte";
import { button, click, close, open, settle, text, type } from "./screen";
import { permissionsOf } from "@/utils/__tests__/permissions";

const goto = vi.fn();
const apiGet = vi.fn(async (path: string): Promise<unknown> => ({ data: answers[path] }));
const apiPost = vi.fn(async (_path: string, _body: unknown): Promise<unknown> => ({}));
const apiPut = vi.fn(async (_path: string, _body: unknown): Promise<unknown> => ({}));
const apiDelete = vi.fn(async (_path: string, _init?: RequestInit): Promise<unknown> => ({}));

vi.mock("$app/state", () => ({ page: { params: { id: "acme" } } }));
vi.mock("$app/navigation", () => ({ goto: (path: string) => goto(path) }));
vi.mock("@/services/api", async (importOriginal) => ({
  ...(await importOriginal<object>()),
  apiGet: (path: string) => apiGet(path),
  apiPost: (path: string, body: unknown) => apiPost(path, body),
  apiPut: (path: string, body: unknown) => apiPut(path, body),
  apiDelete: (path: string, init?: RequestInit) => apiDelete(path, init)
}));

let answers: Record<string, unknown>;
// Removed rows stay hidden as long as the tab lives, so every test has ids of its own
let run = 0;

beforeEach(() => {
  vi.clearAllMocks();
  // A test may have put its own in its place
  apiGet.mockImplementation(async (path: string) => ({ data: answers[path] }));
  run += 1;
  vi.spyOn(console, "error").mockImplementation(() => {});
});

afterEach(() => {
  undo();
  dismiss();
  hold("hidden", false);
  close();
  vi.restoreAllMocks();
});

describe("members", () => {
  const member = (id: string, role: string) => ({
    id: `${id}-${run}`,
    user_id: id,
    role,
    email: `${id}@x.test`,
    joined_at: "2026-12-01T00:00:00Z"
  });
  const invitation = () => ({
    id: `i-${run}`,
    email: "new@x.test",
    role: "member",
    expires_at: "2027-01-05T00:00:00Z"
  });
  const names = () => [...document.querySelectorAll(".person b")].map((b) => b.textContent);
  const asked = () => apiGet.mock.calls.map(([path]) => path);

  function signedInAs(role: string, personal = false): void {
    answers = {
      "/users/me": {
        user: { id: "ann" },
        organization: { id: "acme", name: "Acme", role, personal },
        permissions: permissionsOf(role)
      },
      "/organizations/acme": { organization: { id: "acme", name: "Acme", personal } },
      "/members": { members: [member("bob", "member"), member("ann", role)] },
      "/members/invitations": { invitations: [invitation()] },
      "/settings/api": { items: [], next_cursor: "" }
    };
  }

  /** Removes a member and answers the question that comes before */
  async function remove(email: string): Promise<void> {
    await click(`Remove ${email}`);
    await click("Remove", document.querySelector<HTMLDialogElement>("dialog[open]")!);
  }

  async function invite(emails: string): Promise<void> {
    shellScreen().action!.onclick!();
    await settle();
    await type("textarea", emails);
    document.querySelector("textarea")!.form!.requestSubmit();
    await settle();
  }

  it("shows a viewer the team, lets them leave and asks for no invitations", async () => {
    signedInAs("viewer");
    await open(Members);

    expect(names()).toEqual(["bob@x.test", "ann@x.test"]);
    expect(asked()).not.toContain("/members/invitations");
    expect(shellScreen().action).toBeNull();
    expect(button("Delete organization")).toBeUndefined();

    await click("Leave organization");
    await click("Leave organization", document.querySelector("dialog")!);
    expect(apiPost).toHaveBeenCalledExactlyOnceWith("/members/leave", undefined);
    expect(goto).toHaveBeenCalledExactlyOnceWith("/organizations");
  });

  it("tells the last owner inside the window to appoint another one", async () => {
    signedInAs("owner");
    apiPost.mockRejectedValueOnce(new ApiError(409, "needs an owner", "last_owner"));
    await open(Members);
    await click("Leave organization");
    const dialog = document.querySelector("dialog")!;
    await click("Leave organization", dialog);

    expect(dialog.textContent).toContain("This is the last owner");
    expect(dialog.open).toBe(true);
    expect(goto).not.toHaveBeenCalled();
  });

  it("lets an owner delete the organization", async () => {
    signedInAs("owner");
    await open(Members);
    await click("Delete organization");
    await click("Delete organization", document.querySelector("dialog")!);

    expect(apiDelete).toHaveBeenCalledExactlyOnceWith("/organizations/acme", undefined);
  });

  it("offers neither to leave nor to delete a personal organization", async () => {
    signedInAs("owner", true);
    await open(Members);

    expect(button("Leave organization")).toBeUndefined();
    expect(button("Delete organization")).toBeUndefined();
  });

  it("keeps a removed member hidden in a list that is loaded again, until the undo", async () => {
    signedInAs("owner");
    await open(Members);
    await remove("bob@x.test");
    expect(names()).not.toContain("bob@x.test");
    expect(apiDelete).not.toHaveBeenCalled();

    close();
    await open(Members); // the server still has the member
    expect(names()).not.toContain("bob@x.test");

    undo();
    flushSync();
    expect(names()).toContain("bob@x.test");
    expect(apiDelete).not.toHaveBeenCalled();
  });

  it("revokes an invitation after the time to undo", async () => {
    signedInAs("admin");
    await open(Members);
    await click("Revoke the invitation for new@x.test");
    expect(names()).not.toContain("new@x.test");

    await flush();
    flushSync();
    expect(apiDelete).toHaveBeenCalledExactlyOnceWith(`/members/invitations/i-${run}`, { keepalive: true });
    expect(names()).not.toContain("new@x.test");
  });

  it.each([
    ["a removal", "Remove bob@x.test", () => `/members/bob-${run}`],
    ["a revocation", "Revoke the invitation for new@x.test", () => `/members/invitations/i-${run}`]
  ])("sends %s as soon as the tab is hidden", async (_name, label, path) => {
    signedInAs("owner");
    await open(Members);
    await click(label);
    if (label.startsWith("Remove")) {
      await click("Remove", document.querySelector<HTMLDialogElement>("dialog[open]")!);
    }

    hold("hidden", true);

    expect(apiDelete).toHaveBeenCalledExactlyOnceWith(path(), { keepalive: true });
  });

  it("loads both lists again when the server has not done a removal", async () => {
    signedInAs("owner");
    apiDelete.mockRejectedValueOnce(new ApiError(404, "Not Found", "not_found"));
    await open(Members);
    await remove("bob@x.test");
    // Meanwhile somebody else has removed bob, and the invited one has accepted
    answers["/members"] = { members: [member("ann", "owner"), member("new", "member")] };
    answers["/members/invitations"] = { invitations: [] };

    await flush();
    flushSync();

    expect(names()).toEqual(["ann@x.test", "new@x.test"]);
  });

  it("sends an invitation again", async () => {
    signedInAs("owner");
    await open(Members);
    await click("Send again: new@x.test");

    expect(apiPost).toHaveBeenCalledExactlyOnceWith("/members/invitations", { email: "new@x.test", role: "member" });
    expect(bar.notice?.message).toBe("Invitation sent to new@x.test again");
  });

  it("sends the addresses that it can and keeps the others in the field", async () => {
    signedInAs("owner");
    apiPost
      .mockResolvedValueOnce({})
      .mockRejectedValueOnce(new ApiError(409, "a member", "already_member"))
      .mockResolvedValueOnce({});
    await open(Members);
    await invite("a@x.test, bob@x.test\nc@x.test, A@x.test");

    expect(apiPost.mock.calls.map(([, body]) => body)).toEqual(
      ["a@x.test", "bob@x.test", "c@x.test"].map((email) => ({ email, role: "member" }))
    );
    expect(document.querySelector("textarea")!.value).toBe("bob@x.test");
    expect(text()).toContain("Invitations sent to: a@x.test, c@x.test");
    expect(text()).toContain("bob@x.test: This person is already a member");
    expect(bar.notice?.message).toBe("2 invitations sent");
  });

  it("closes the form when all are sent", async () => {
    signedInAs("owner");
    await open(Members);
    await invite("a@x.test");

    expect(document.querySelector("textarea")).toBeNull();
    expect(asked().filter((path) => path === "/members/invitations")).toHaveLength(2);
  });

  it("does not offer an administrator to invite an administrator", async () => {
    signedInAs("admin");
    await open(Members);
    shellScreen().action!.onclick!();
    await settle();

    const offered = [...document.querySelectorAll<HTMLInputElement>('form input[type="radio"]')];
    expect(offered.map((input) => input.value)).toEqual(expect.arrayContaining(["viewer", "member"]));
    expect(offered.map((input) => input.value)).not.toContain("admin");
  });

  it("goes back to the old role when the server refuses the new one", async () => {
    signedInAs("owner");
    apiPut.mockRejectedValueOnce(new ApiError(409, "needs an owner", "last_owner"));
    await open(Members);
    const role = document.querySelector<HTMLSelectElement>(".person select")!;
    role.value = "viewer";
    role.dispatchEvent(new Event("change", { bubbles: true }));
    await settle();

    expect(apiPut).toHaveBeenCalledExactlyOnceWith(`/members/bob-${run}`, { role: "viewer" });
    expect(bar.notice?.message).toContain("This is the last owner");
    expect(document.querySelector<HTMLSelectElement>(".person select")!.value).toBe("member");
  });

  it("names the API keys that keep working before a member is removed", async () => {
    signedInAs("owner");
    const key = (id: string, over: object = {}) => ({ id, name: `Key ${id}`, hint: "a1B2", enabled: true, ...over });
    const items = [key("ci"), key("off", { enabled: false }), key("old", { expires_at: "2020-01-01T00:00:00Z" })];
    answers["/settings/api"] = { items, next_cursor: "" };
    await open(Members);
    await click("Remove bob@x.test");
    const dialog = document.querySelector<HTMLDialogElement>("dialog[open]")!;

    expect(dialog.textContent).toContain("documents and templates stay");
    expect(dialog.textContent).toContain("Key ci");
    expect(dialog.textContent).not.toContain("Key off");
    expect(dialog.textContent).not.toContain("Key old");
    await click("Cancel", dialog);
    expect(names()).toContain("bob@x.test");
  });

  it("does not let the removal be confirmed while the keys are read", async () => {
    signedInAs("owner");
    apiGet.mockImplementation(async (path) =>
      path === "/settings/api" ? new Promise(() => {}) : { data: answers[path] }
    );
    await open(Members);
    await click("Remove bob@x.test");
    const dialog = document.querySelector<HTMLDialogElement>("dialog[open]")!;

    expect(button("Remove", dialog)!.disabled).toBe(true);
    await click("Cancel", dialog);
    expect(names()).toContain("bob@x.test");
  });

  it("lets an owner give the ownership away and reads the rights again", async () => {
    signedInAs("owner");
    await open(Members);
    await click("Make bob@x.test the owner");
    await click("Transfer ownership", document.querySelector<HTMLDialogElement>("dialog[open]")!);

    expect(apiPost).toHaveBeenCalledExactlyOnceWith("/members/transfer", { member_id: `bob-${run}` });
    expect(asked().filter((path) => path === "/users/me")).toHaveLength(2);
  });

  it.each([
    ["admin", false],
    ["owner", true]
  ])("offers no transfer to an %s, personal organization: %s", async (role, personal) => {
    signedInAs(role, personal);
    await open(Members);

    expect(button("Make bob@x.test the owner")).toBeUndefined();
  });

  it("goes to the list when the organization is not the current one", async () => {
    signedInAs("viewer");
    apiGet.mockImplementation(async (path) => {
      if (path === "/organizations/acme") {
        throw new ApiError(404, "Not Found", "not_found");
      }
      return { data: answers[path] };
    });
    await open(Members);

    expect(goto).toHaveBeenCalledExactlyOnceWith("/organizations");
    expect(names()).toEqual([]);
  });
});
