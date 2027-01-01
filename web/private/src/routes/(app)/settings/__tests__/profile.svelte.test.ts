import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { useCurrentUser } from "@/composables/useCurrentUser.svelte";
import { getLocale, setLocale } from "@/i18n/index.svelte";
import { ApiError } from "@/services/api";
import Profile from "../profile/+page.svelte";
import { profile, settle } from "./answers";

type Navigation = { to: { url: URL }; willUnload: boolean; cancel: () => void };

const apiPatch = vi.fn(async (_path: string, _body: unknown): Promise<unknown> => ({ data: profile() }));
const apiPost = vi.fn(async (_path: string, _body: unknown): Promise<unknown> => ({}));
let leave: (navigation: Navigation) => void;
let page: ReturnType<typeof mount>;
let passwordless = false;

vi.mock("$app/navigation", () => ({
  beforeNavigate: (callback: typeof leave) => (leave = callback),
  goto: vi.fn()
}));
vi.mock("@/services/api", async (original) => ({
  ...(await original<object>()),
  apiGet: async () => {
    const me = profile();
    return { data: { ...me, user: { ...me.user, has_password: !passwordless } } };
  },
  apiPatch: (path: string, body: unknown) => apiPatch(path, body),
  apiPost: (path: string, body: unknown) => apiPost(path, body)
}));

const input = (name: string) => document.querySelector<HTMLInputElement>(`input[name="${name}"]`)!;

function type(name: string, value: string): void {
  input(name).value = value;
  input(name).dispatchEvent(new Event("input", { bubbles: true }));
  flushSync();
}

async function submit(field: string): Promise<void> {
  input(field).form!.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
  await settle();
}

/** A click on a link to another page of the application: true if the page has refused it. */
function blocked(path = "/templates"): boolean {
  const cancel = vi.fn();
  leave({ to: { url: new URL(path, "http://localhost") }, willUnload: false, cancel });
  flushSync();
  return cancel.mock.calls.length > 0;
}

beforeEach(async () => {
  apiPatch.mockClear();
  apiPost.mockClear();
  setLocale("en");
  passwordless = false;
  await useCurrentUser().loadUserData();
  page = mount(Profile, { target: document.body });
  flushSync();
});

afterEach(() => {
  unmount(page);
  vi.restoreAllMocks();
  document.body.innerHTML = "";
});

it("sends only the changed name", async () => {
  type("first-name", " Anna ");
  await submit("first-name");

  expect(apiPatch).toHaveBeenCalledExactlyOnceWith("/users/me", { first_name: "Anna" });
});

it("is clean after a save, with the profile that the server returns", async () => {
  const me = profile();
  apiPatch.mockResolvedValueOnce({ data: { ...me, user: { ...me.user, first_name: "Anna" } } });
  type("first-name", "Anna");
  await submit("first-name");

  expect(blocked()).toBe(false);
});

it("does not remove a name", async () => {
  type("last-name", "");
  await submit("last-name");

  expect(apiPatch).not.toHaveBeenCalled();
  expect(input("last-name").getAttribute("aria-invalid")).toBe("true");
});

it("changes the language at once and keeps it on the server", async () => {
  document.querySelector<HTMLInputElement>('input[type="radio"][value="de"]')!.click();
  await settle();

  expect(getLocale()).toBe("de");
  expect(apiPatch).toHaveBeenCalledExactlyOnceWith("/users/me", { locale: "de" });
});

it("asks for the new address and shows both until it is confirmed", async () => {
  type("new-email", "new@example.com");
  type("password", "secret123");
  await submit("new-email");

  expect(apiPost).toHaveBeenCalledExactlyOnceWith("/users/me/email", {
    new_email: "new@example.com",
    password: "secret123"
  });
  expect(document.body.textContent).toContain("Waiting for confirmation: new@example.com");
  expect(document.body.textContent).toContain("Your email: ann@example.com");
  expect([input("new-email").value, input("password").value]).toEqual(["", ""]);
});

it.each([
  ["current_password_invalid", "The current password is wrong."],
  ["password_not_set", "The account has no password yet."],
  ["email_not_configured", "Email is not set up on this server."],
  ["validation_failed", "Enter a valid address that is not your present one."]
])("explains the refusal %s and keeps the input", async (code, text) => {
  vi.spyOn(console, "error").mockImplementation(() => {});
  apiPost.mockRejectedValueOnce(new ApiError(400, "refused", code));
  type("new-email", "new@example.com");
  type("password", "secret123");
  await submit("new-email");

  expect(document.body.textContent).toContain(text);
  expect(document.body.textContent).not.toContain("Waiting for confirmation");
  expect(input("new-email").value).toBe("new@example.com");
});

it("asks before unsaved input is left", () => {
  expect(blocked()).toBe(false);

  type("first-name", "Anna");

  expect(blocked()).toBe(true);
  expect(document.querySelector("dialog")!.open).toBe(true);
  // A session that has ended goes to the sign-in page without a question
  expect(blocked("/auth/signin")).toBe(false);
});

it("does not take what a password manager fills for unsaved input", () => {
  type("password", "secret123");
  type("new-email", "Ann@Example.com");

  expect(blocked()).toBe(false);
  expect(input("new-email").autocomplete).toBe("off");

  type("new-email", "new@example.com");

  expect(blocked()).toBe(true);
});

it("offers an account without a password to set one instead of asking for it", async () => {
  passwordless = true;
  await useCurrentUser().loadUserData();
  flushSync();

  expect(input("new-email")).toBeNull();
  expect(input("password")).toBeNull();
  expect(document.querySelector('a[href="/auth/password/forgot"]')).not.toBeNull();
});
