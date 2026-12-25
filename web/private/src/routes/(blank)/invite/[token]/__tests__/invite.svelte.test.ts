import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ApiError } from "@/services/api";
import { openInvitation, rememberInvitation } from "@/utils/invitation";
import Invite from "../+page.svelte";

const goto = vi.fn();
const logout = vi.fn(async () => {});
const acceptInvitation = vi.fn(async (_token: string): Promise<unknown> => ({
  joined: true,
  opened: true,
  alreadyMember: false
}));
const apiGet = vi.fn(async (path: string): Promise<unknown> => ({ data: answers[path] }));
const assign = vi.fn();

vi.mock("$app/state", () => ({ page: { params: { token: "abc" } } }));
vi.mock("$app/navigation", () => ({ goto: (path: string) => goto(path) }));
vi.mock("@/utils/auth", () => ({
  logout: () => logout(),
  acceptInvitation: (token: string) => acceptInvitation(token)
}));
vi.mock("@/services/api", async (importOriginal) => ({
  ...(await importOriginal<object>()),
  apiGet: (path: string) => apiGet(path)
}));

let store: Map<string, string>;
let answers: Record<string, unknown>;
let page: Record<string, never>;

const settle = async (): Promise<void> => {
  await new Promise((resolve) => setTimeout(resolve));
  flushSync();
};

async function open(signedInAs?: string): Promise<void> {
  if (signedInAs) {
    localStorage.setItem("access_token", "token");
    answers["/users/me"] = { user: { email: signedInAs } };
  }
  page = mount(Invite, { target: document.body });
  await settle();
}

const buttons = () => [...document.querySelectorAll("button")].map((b) => b.textContent?.trim());

async function click(text: string): Promise<void> {
  [...document.querySelectorAll("button")].find((b) => b.textContent?.trim() === text)!.click();
  await settle();
}

beforeEach(() => {
  vi.clearAllMocks();
  store = new Map();
  vi.stubGlobal("localStorage", {
    getItem: (key: string) => store.get(key) ?? null,
    setItem: (key: string, value: string) => store.set(key, value),
    removeItem: (key: string) => store.delete(key)
  });
  vi.stubGlobal("location", { assign });
  vi.spyOn(console, "error").mockImplementation(() => {});
  answers = {
    "/invitations/abc": {
      email: "new@example.com",
      role: "member",
      organization_name: "Acme",
      invited_by: "Ann Lee",
      expires_at: "2027-01-01T00:00:00Z"
    }
  };
});

afterEach(() => {
  unmount(page);
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

it("shows the invitation and remembers it for the sign-in", async () => {
  await open();

  for (const text of ["Acme", "Ann Lee", "Member", "new@example.com"]) {
    expect(document.body.textContent).toContain(text);
  }
  expect(buttons()).toEqual(["Sign In", "Create Account"]);
  expect(openInvitation()).toEqual({ token: "abc", email: "new@example.com" });
  await click("Create Account");
  expect(goto).toHaveBeenCalledExactlyOnceWith("/auth/signup");
});

it("tells that the link does not work and forgets it", async () => {
  rememberInvitation({ token: "abc", email: "new@example.com" });
  apiGet.mockRejectedValueOnce(new ApiError(404, "gone", "invitation_invalid"));
  await open();

  expect(document.body.textContent).toContain("This invitation does not work any more");
  expect(openInvitation()).toBeNull();
});

it("lets the person try again after another error", async () => {
  apiGet.mockRejectedValueOnce(new TypeError("Failed to fetch"));
  await open();
  expect(document.body.textContent).not.toContain("does not work any more");
  await click("Try again");

  expect(buttons()).toEqual(["Sign In", "Create Account"]);
});

it("accepts for the invited address and opens the organization", async () => {
  await open("New@Example.com");
  expect(openInvitation()).toBeNull();
  await click("Accept the invitation");

  expect(acceptInvitation).toHaveBeenCalledExactlyOnceWith("abc");
  expect(assign).toHaveBeenCalledExactlyOnceWith("/dashboard");
});

it("tells a member that nothing has changed", async () => {
  acceptInvitation.mockResolvedValueOnce({ joined: true, opened: true, alreadyMember: true });
  await open("new@example.com");
  await click("Accept the invitation");

  expect(document.body.textContent).toContain("You are already a member of Acme");
  expect(assign).not.toHaveBeenCalled();
  await click("Open goSign");
  expect(assign).toHaveBeenCalledExactlyOnceWith("/dashboard");
});

it("asks a new member to sign in again when the organization was not opened", async () => {
  acceptInvitation.mockResolvedValueOnce({ joined: true, opened: false, alreadyMember: false });
  await open("new@example.com");
  await click("Accept the invitation");

  expect(document.body.textContent).toContain("You are a member of Acme now. Sign in again to open it.");
  expect(buttons()).toEqual(["Sign In"]);
  await click("Sign In");
  expect(logout).toHaveBeenCalledOnce();
  expect(openInvitation()).toBeNull(); // the link is used up
});

it("offers to sign out to who is signed in with another address", async () => {
  await open("other@example.com");

  expect(buttons()).toEqual(["Sign Out", "Open goSign"]);
  expect(document.body.textContent).toContain("other@example.com");
  expect(openInvitation()).toBeNull(); // the next sign-in is not for the invitation
  await click("Sign Out");
  expect(openInvitation()).toEqual({ token: "abc", email: "new@example.com" });
  expect(logout).toHaveBeenCalledOnce();
});

it.each([
  ["invitation_invalid", "This invitation does not work any more"],
  ["invitation_email_mismatch", "Sign Out"],
  [undefined, "The invitation could not be accepted"]
])("shows the refusal %s", async (code, text) => {
  acceptInvitation.mockResolvedValueOnce({ joined: false, code });
  await open("new@example.com");
  await click("Accept the invitation");

  expect(document.body.textContent).toContain(text);
  expect(assign).not.toHaveBeenCalled();
});

it("asks to sign in when the session has ended", async () => {
  apiGet.mockImplementation(async (path) => {
    if (path === "/users/me") {
      localStorage.removeItem("access_token");
      throw new ApiError(401, "Unauthorized");
    }
    return { data: answers[path] };
  });
  await open("new@example.com");

  expect(buttons()).toEqual(["Sign In", "Create Account"]);
  expect(openInvitation()).not.toBeNull();
});
