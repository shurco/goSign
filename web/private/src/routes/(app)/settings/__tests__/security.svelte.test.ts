import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ApiError } from "@/services/api";
import Security from "../security/+page.svelte";
import { settle } from "./answers";

const apiPost = vi.fn(async (_path: string, _body: unknown): Promise<unknown> => ({
  data: { access_token: "access", refresh_token: "refresh" }
}));
const keepOwnPair = vi.fn();
let leave: (navigation: { to: { url: URL }; willUnload: boolean; cancel: () => void }) => void;
let page: ReturnType<typeof mount>;

vi.mock("$app/navigation", () => ({
  beforeNavigate: (callback: typeof leave) => (leave = callback),
  goto: vi.fn()
}));
vi.mock("@/services/api", async (original) => ({
  ...(await original<object>()),
  apiPost: (path: string, body: unknown) => apiPost(path, body)
}));
vi.mock("@/utils/auth", async (original) => ({
  ...(await original<object>()),
  keepOwnPair: (access: string, refresh: string) => keepOwnPair(access, refresh)
}));

const input = (name: string) => document.querySelector<HTMLInputElement>(`input[name="${name}"]`)!;

function type(name: string, value: string): void {
  input(name).value = value;
  input(name).dispatchEvent(new Event("input", { bubbles: true }));
  flushSync();
}

/** A click on a link to another page of the application: true if the page has refused it. */
function blocked(): boolean {
  const cancel = vi.fn();
  leave({ to: { url: new URL("http://localhost/templates") }, willUnload: false, cancel });
  flushSync();
  return cancel.mock.calls.length > 0;
}

async function send(current: string, next: string, repeat = next): Promise<void> {
  for (const [name, value] of [
    ["current-password", current],
    ["new-password", next],
    ["repeat-password", repeat]
  ]) {
    type(name, value);
  }
  document.querySelector("form")!.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
  await settle();
}

beforeEach(() => {
  apiPost.mockClear();
  keepOwnPair.mockClear();
  page = mount(Security, { target: document.body });
  flushSync();
});

afterEach(() => {
  unmount(page);
  document.body.innerHTML = "";
});

it("changes the password, keeps the new tokens and empties the form", async () => {
  await send("old-secret", "new-secret");

  expect(apiPost).toHaveBeenCalledExactlyOnceWith("/users/me/password", {
    current_password: "old-secret",
    new_password: "new-secret"
  });
  expect(keepOwnPair).toHaveBeenCalledExactlyOnceWith("access", "refresh");
  expect(input("current-password").value).toBe("");
});

it("says beside the button that the other sessions end", () => {
  expect(document.body.textContent).toContain("A new password ends your other sessions.");
});

it.each([
  ["a short password", "old-secret", "short", "short"],
  ["two different passwords", "old-secret", "new-secret", "new-secre"]
])("does not send %s", async (_case, current, next, repeat) => {
  await send(current, next, repeat);

  expect(apiPost).not.toHaveBeenCalled();
});

it("tells that the current password is wrong", async () => {
  apiPost.mockRejectedValueOnce(new ApiError(400, "refused", "current_password_invalid"));
  await send("wrong-one", "new-secret");

  expect(input("current-password").getAttribute("aria-invalid")).toBe("true");
  expect(document.body.textContent).toContain("The current password is wrong.");
  expect(keepOwnPair).not.toHaveBeenCalled();
});

it("shows the way to a first password", async () => {
  apiPost.mockRejectedValueOnce(new ApiError(400, "refused", "password_not_set"));
  await send("whatever-1", "new-secret");

  expect(document.querySelector('a[href="/auth/password/forgot"]')).not.toBeNull();
});

it.each(["new-password", "repeat-password"])("asks before the input of %s is left", (name) => {
  type(name, "new-secret");

  expect(blocked()).toBe(true);
});

it("lets go when only the current password is filled, as a password manager does", () => {
  type("current-password", "old-secret");

  expect(blocked()).toBe(false);
});
