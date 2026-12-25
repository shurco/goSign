import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ApiError } from "@/services/api";
import General from "../general/+page.svelte";

const apiPost = vi.fn(async (_path: string, _body: unknown): Promise<unknown> => ({}));
let page: ReturnType<typeof mount>;

vi.mock("@/services/api", async (importOriginal) => ({
  ...(await importOriginal<object>()),
  apiPost: (path: string, body: unknown) => apiPost(path, body)
}));

const input = (name: string) => document.querySelector<HTMLInputElement>(`input[name="${name}"]`)!;

async function submit(): Promise<void> {
  for (const [name, value] of [
    ["new-email", "new@example.com"],
    ["password", "secret"]
  ]) {
    input(name).value = value;
    input(name).dispatchEvent(new Event("input", { bubbles: true }));
  }
  document.querySelector("form")!.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
  await new Promise((resolve) => setTimeout(resolve));
  flushSync();
}

beforeEach(() => {
  apiPost.mockClear();
  vi.spyOn(console, "error").mockImplementation(() => {});
  page = mount(General, { target: document.body });
});

afterEach(() => {
  unmount(page);
  vi.restoreAllMocks();
});

it("asks for the new address and tells where the link has gone", async () => {
  await submit();

  expect(apiPost).toHaveBeenCalledExactlyOnceWith("/users/me/email", {
    new_email: "new@example.com",
    password: "secret"
  });
  expect(document.querySelector('[role="alert"]')?.textContent).toContain("If no other account uses new@example.com");
  expect([input("new-email").value, input("password").value]).toEqual(["", ""]);
});

it.each([
  ["current_password_invalid", "The password is wrong."],
  ["password_not_set", "Your account has no password yet."],
  ["validation_failed", "Enter a valid address"],
  ["email_not_configured", "The address cannot be changed"],
  ["rate_limited", "refused"], // the message of the API client tells when to try again
  ["internal", "An error occurred"]
])("explains the refusal %s and keeps the input", async (code, text) => {
  apiPost.mockRejectedValueOnce(new ApiError(400, "refused", code));
  await submit();

  expect(document.querySelector("form")!.textContent).toContain(text);
  expect(document.body.textContent).not.toContain("If no other account uses");
  expect(input("new-email").value).toBe("new@example.com");
});
