import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "@/services/api";
import Members from "../[organization_id]/members/+page.svelte";
import Organizations from "../+page.svelte";

// jsdom has no Web Animations, which the transitions of the modals use.
Element.prototype.animate = () => ({ cancel: () => {} }) as unknown as Animation;

const goto = vi.fn();
const switchOrganization = vi.fn(async (_id: string) => true);
const apiGet = vi.fn(async (path: string): Promise<unknown> => ({ data: answers[path] }));
const apiPost = vi.fn(async (_path: string, _body: unknown): Promise<unknown> => ({
  data: { organization: { id: "new" } }
}));
const apiDelete = vi.fn(async (_path: string): Promise<unknown> => ({}));
const apiPut = vi.fn(async (_path: string, _body: unknown): Promise<unknown> => ({}));
const alert = vi.fn();

vi.mock("$app/state", () => ({ page: { params: { organization_id: "acme" } } }));
vi.mock("$app/navigation", () => ({ goto: (path: string) => goto(path) }));
vi.mock("@/utils/auth", () => ({ switchOrganization: (id: string) => switchOrganization(id) }));
vi.mock("@/services/api", async (importOriginal) => ({
  ...(await importOriginal<object>()),
  apiGet: (path: string) => apiGet(path),
  apiPost: (path: string, body: unknown) => apiPost(path, body),
  apiPut: (path: string, body: unknown) => apiPut(path, body),
  apiDelete: (path: string) => apiDelete(path)
}));

let answers: Record<string, unknown>;
let page: Record<string, never>;

const settle = async (): Promise<void> => {
  await new Promise((resolve) => setTimeout(resolve));
  flushSync();
};

async function open(Page: typeof Members | typeof Organizations): Promise<void> {
  page = mount(Page, { target: document.body });
  await settle();
}

const button = (text: string): HTMLButtonElement | undefined =>
  [...document.querySelectorAll("button")].find((b) => b.textContent?.trim() === text || b.title === text);

async function click(text: string): Promise<void> {
  button(text)!.click();
  await settle();
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.stubGlobal("alert", alert);
  vi.stubGlobal("confirm", () => true);
  vi.spyOn(console, "error").mockImplementation(() => {});
});

afterEach(() => {
  unmount(page);
  vi.restoreAllMocks();
});

describe("organizations", () => {
  const organization = (id: string, current: boolean, role = "viewer") => ({
    id,
    name: `Org ${id}`,
    description: "",
    role,
    personal: id === "home",
    members_count: 2,
    current,
    created_at: "2026-12-25"
  });

  beforeEach(() => {
    answers = { "/organizations": { organizations: [organization("home", false), organization("acme", true)] } };
  });

  it("switches to another organization, but not to the current one", async () => {
    await open(Organizations);
    await click("Org acme");
    expect(switchOrganization).not.toHaveBeenCalled();
    await click("Org home");

    expect(switchOrganization).toHaveBeenCalledExactlyOnceWith("home");
    expect(alert).not.toHaveBeenCalled();
  });

  it("tells when the switch has failed", async () => {
    switchOrganization.mockResolvedValueOnce(false);
    await open(Organizations);
    await click("Org home");

    expect(alert).toHaveBeenCalledExactlyOnceWith("Failed to switch the organization. Please try again.");
  });

  it("creates an organization after a refused try", async () => {
    apiPost.mockRejectedValueOnce(new ApiError(400, "Name must be at most 100 characters"));
    await open(Organizations);
    await click("Create Organization");
    const name = document.querySelector<HTMLInputElement>('input[placeholder="Enter organization name"]')!;
    name.value = "Acme";
    name.dispatchEvent(new Event("input", { bubbles: true }));
    const submit = [...document.querySelectorAll("button")].filter(
      (b) => b.textContent?.trim() === "Create Organization"
    )[1];
    submit.click();
    await settle();
    expect(alert).toHaveBeenCalledOnce();
    submit.click();
    await settle();

    expect(apiPost).toHaveBeenCalledTimes(2);
    expect(apiPost).toHaveBeenLastCalledWith("/organizations", { name: "Acme", description: "" });
    expect(apiGet).toHaveBeenCalledTimes(2); // the list is loaded again
  });

  it("offers the actions only for the current organization and the role in it", async () => {
    await open(Organizations);
    expect(document.querySelectorAll('button[title="Manage Members"]')).toHaveLength(1);
    expect(button("Edit Organization")).toBeUndefined();
    unmount(page);

    answers = { "/organizations": { organizations: [organization("acme", true, "admin")] } };
    await open(Organizations);
    expect(button("Edit Organization")).toBeDefined();
  });
});

describe("members", () => {
  const member = (id: string, role: string) => ({ id: `m-${id}`, user_id: id, role, email: `${id}@example.com` });

  function signedInAs(role: string, personal = false): void {
    answers = {
      "/users/me": {
        user: { id: "ann" },
        organization: { id: "acme", name: "Acme", role, personal },
        server_admin: false
      },
      "/organizations/acme": { organization: { id: "acme", name: "Acme", personal } },
      "/members": { members: [member("bob", "owner"), member("ann", role)] },
      "/members/invitations": { invitations: [] }
    };
  }

  const asked = () => apiGet.mock.calls.map(([path]) => path);

  it("lets a viewer leave, but not manage", async () => {
    signedInAs("viewer");
    await open(Members);

    expect(asked()).not.toContain("/members/invitations");
    expect(document.querySelectorAll("select")).toHaveLength(0);
    for (const action of ["Invite Member", "Remove Member", "Delete Organization"]) {
      expect(button(action), action).toBeUndefined();
    }

    await click("Exit Organization");
    expect(apiDelete).toHaveBeenCalledExactlyOnceWith("/members/m-ann");
    expect(goto).toHaveBeenCalledExactlyOnceWith("/organizations");
  });

  it("tells the last owner to appoint another one", async () => {
    signedInAs("owner");
    apiDelete.mockRejectedValueOnce(new ApiError(409, "The organization needs an owner", "last_owner"));
    await open(Members);
    await click("Exit Organization");

    expect(alert).toHaveBeenCalledExactlyOnceWith(
      "You are the last owner. Make another member an owner first, or delete the organization."
    );
    expect(goto).not.toHaveBeenCalled();
  });

  it("lets an owner manage and delete the organization", async () => {
    signedInAs("owner");
    await open(Members);

    expect(asked()).toContain("/members/invitations");
    expect(button("Invite Member")).toBeDefined();
    expect(document.querySelectorAll("table select")).toHaveLength(1); // not for the own role

    await click("Delete Organization");
    expect(apiDelete).toHaveBeenCalledExactlyOnceWith("/organizations/acme");
    expect(goto).toHaveBeenCalledExactlyOnceWith("/organizations");
  });

  it("goes back to the old role when the server refuses the new one", async () => {
    signedInAs("owner");
    apiPut.mockRejectedValueOnce(new ApiError(409, "The organization needs an owner", "last_owner"));
    await open(Members);
    const role = document.querySelector<HTMLSelectElement>("table select")!;
    role.value = "viewer";
    role.dispatchEvent(new Event("change", { bubbles: true }));
    await settle();

    expect(apiPut).toHaveBeenCalledExactlyOnceWith("/members/m-bob", { role: "viewer" });
    expect(alert).toHaveBeenCalledExactlyOnceWith("Failed to change the role");
    expect(document.querySelector<HTMLSelectElement>("table select")!.value).toBe("owner");
  });

  it.each([
    [new ApiError(409, "a member", "already_member"), "This person is already a member of the organization"],
    [new ApiError(503, "no email", "email_not_configured"), "email is not configured on the server"],
    [new ApiError(502, "refused", "internal"), "the email could not be sent"],
    [new ApiError(502, "HTTP 502"), "HTTP 502"], // of a proxy: the invitation may be stored
    [new ApiError(400, "Email is wrong", "validation_failed"), "Email is wrong"],
    [null, "Invitation sent successfully!"]
  ])("invites a person and tells how it went: %s", async (error, text) => {
    signedInAs("owner");
    if (error) {
      apiPost.mockRejectedValueOnce(error);
    }
    await open(Members);
    await click("Invite Member");
    const email = document.querySelector<HTMLInputElement>("#invite-email")!;
    email.value = "new@example.com";
    email.dispatchEvent(new Event("input", { bubbles: true }));
    await click("Send Invitation");

    expect(apiPost).toHaveBeenCalledExactlyOnceWith("/members/invitations", {
      email: "new@example.com",
      role: "member"
    });
    expect(alert).toHaveBeenCalledExactlyOnceWith(expect.stringContaining(text));
    expect(asked().filter((path) => path === "/members/invitations")).toHaveLength(error ? 1 : 2);
  });

  it("does nothing without a confirmation", async () => {
    signedInAs("owner");
    vi.stubGlobal("confirm", () => false);
    await open(Members);
    await click("Exit Organization");
    await click("Delete Organization");

    expect(apiDelete).not.toHaveBeenCalled();
  });

  it("offers neither to leave nor to delete a personal organization", async () => {
    signedInAs("owner", true);
    await open(Members);

    expect(button("Exit Organization")).toBeUndefined();
    expect(button("Delete Organization")).toBeUndefined();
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
  });
});
