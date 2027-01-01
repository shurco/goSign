import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { d } from "@/i18n/index.svelte";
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
const apiPost = vi.fn(async (path: string, _body: unknown): Promise<unknown> => ({ data: answers[path] }));
const assign = vi.fn();
let hash: string;

vi.mock("$app/navigation", () => ({ goto: (path: string) => goto(path) }));
vi.mock("@/utils/auth", () => ({
  logout: () => logout(),
  signedIn: () => localStorage.getItem("firmisto_session") !== null,
  acceptInvitation: (token: string) => acceptInvitation(token)
}));
vi.mock("@/services/api", async (importOriginal) => ({
  ...(await importOriginal<object>()),
  apiGet: (path: string) => apiGet(path),
  apiPost: (path: string, body: unknown) => apiPost(path, body)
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
    localStorage.setItem("firmisto_session", "u1 o1");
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
  hash = "#token=abc";
  vi.stubGlobal("location", {
    assign,
    pathname: "/invite",
    search: "",
    get hash() {
      return hash;
    }
  });
  vi.spyOn(history, "replaceState").mockImplementation(() => {
    hash = "";
  });
  vi.spyOn(console, "error").mockImplementation(() => {});
  answers = {
    "/invitations/preview": {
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

  // The date is written in the language of the interface, not of the browser
  for (const text of ["Acme", "Ann Lee", "Member", "new@example.com", d("2027-01-01T00:00:00Z")]) {
    expect(document.body.textContent).toContain(text);
  }
  expect(buttons()).toEqual(["Sign In", "Create Account"]);
  expect(openInvitation()).toEqual({ token: "abc", email: "new@example.com" });
  expect(apiPost).toHaveBeenCalledExactlyOnceWith("/invitations/preview", { token: "abc" });
  expect(history.replaceState).toHaveBeenCalledExactlyOnceWith(history.state, "", "/invite");
  await click("Create Account");
  expect(goto).toHaveBeenCalledExactlyOnceWith("/auth/signup");
});

it("goes on with the remembered invitation after the sign-in", async () => {
  hash = "";
  rememberInvitation({ token: "abc", email: "new@example.com" });
  await open("new@example.com");

  expect(apiPost).toHaveBeenCalledExactlyOnceWith("/invitations/preview", { token: "abc" });
  expect(buttons()).toEqual(["Accept the invitation"]);
  expect(acceptInvitation).not.toHaveBeenCalled(); // only the button accepts
});

it("tells that the link is not complete without a token", async () => {
  hash = "";
  await open();

  expect(document.querySelector('[role="alert"]')?.textContent).toContain("This link is not complete");
  expect(apiPost).not.toHaveBeenCalled();
});

it("tells that the link does not work and forgets it", async () => {
  rememberInvitation({ token: "abc", email: "new@example.com" });
  apiPost.mockRejectedValueOnce(new ApiError(404, "gone", "invitation_invalid"));
  await open();

  expect(document.body.textContent).toContain("This invitation does not work any more");
  expect(openInvitation()).toBeNull();
});

it("lets the person try again after another error", async () => {
  apiPost.mockRejectedValueOnce(new TypeError("Failed to fetch"));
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
  expect(assign).toHaveBeenCalledExactlyOnceWith("/documents");
});

it("tells a member that nothing has changed", async () => {
  acceptInvitation.mockResolvedValueOnce({ joined: true, opened: true, alreadyMember: true });
  await open("new@example.com");
  await click("Accept the invitation");

  expect(document.body.textContent).toContain("You are already a member of Acme");
  expect(assign).not.toHaveBeenCalled();
  await click("Open Firmisto");
  expect(assign).toHaveBeenCalledExactlyOnceWith("/documents");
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

  expect(buttons()).toEqual(["Sign Out", "Open Firmisto"]);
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
      localStorage.removeItem("firmisto_session");
      throw new ApiError(401, "Unauthorized");
    }
    return { data: answers[path] };
  });
  await open("new@example.com");

  expect(buttons()).toEqual(["Sign In", "Create Account"]);
  expect(openInvitation()).not.toBeNull();
});
