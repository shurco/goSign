import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ApiError } from "@/services/api";
import SignIn from "../signin/+page.svelte";

const apiPost = vi.fn(async (_path: string, _body: unknown): Promise<unknown> => ({}));
let page: ReturnType<typeof mount>;

vi.mock("$app/state", () => ({ page: { url: new URL("https://app.example.com/auth/signin") } }));
vi.mock("$app/navigation", () => ({ goto: vi.fn() }));
vi.mock("@/services/api", async (original) => ({
  ...(await original<object>()),
  apiPost: (path: string, body: unknown) => apiPost(path, body)
}));

const field = (name: string) => document.querySelector<HTMLInputElement>(`input[name="${name}"]`);

function type(name: string, value: string): void {
  field(name)!.value = value;
  field(name)!.dispatchEvent(new Event("input", { bubbles: true }));
  flushSync();
}

async function submit(): Promise<void> {
  document.querySelector("form")!.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
  await new Promise((resolve) => setTimeout(resolve));
  flushSync();
}

function press(text: string): void {
  [...document.querySelectorAll("button")].find((button) => button.textContent?.trim() === text)!.click();
  flushSync();
}

/** Passes the password and stops at the code. */
async function toCode(): Promise<void> {
  apiPost.mockResolvedValueOnce({ data: { two_factor: true, challenge: "pending-1" } });
  type("email", "ann@example.com");
  type("password", "SecureP@ss1");
  await submit();
}

beforeEach(() => {
  apiPost.mockReset();
  page = mount(SignIn, { target: document.body });
  flushSync();
});

afterEach(() => {
  unmount(page);
  document.body.innerHTML = "";
});

it("takes a recovery code in place of one from the app", async () => {
  await toCode();
  press("Use a recovery code");

  type("code", "abcde");
  await submit();
  expect(apiPost).toHaveBeenCalledTimes(1); // too short to send

  apiPost.mockResolvedValueOnce({ data: {} });
  type("code", "abcde-fghij");
  await submit();

  expect(apiPost).toHaveBeenLastCalledWith("/auth/2fa/challenge", { challenge: "pending-1", code: "abcde-fghij" });
});

it("asks for the password again when the attempt is over", async () => {
  await toCode();
  apiPost.mockRejectedValueOnce(new ApiError(400, "refused", "sign_in_expired"));

  type("code", "000000");
  await submit();

  expect(field("password")!.value).toBe("");
  expect(document.body.textContent).toContain("This sign-in has expired.");
});
