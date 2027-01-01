import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ApiError } from "@/services/api";
import TwoFactor from "../security/TwoFactor.svelte";
import { pageForm, settle } from "./answers";

const apiPost = vi.fn(async (_path: string, _body: unknown): Promise<unknown> => ({}));
const confirmWithProvider = vi.fn();
let page: ReturnType<typeof mount>;
let enabled = true;

vi.mock("@/composables/useCurrentUser.svelte", () => ({
  useCurrentUser: () => ({
    get profile() {
      return { user: { two_factor: enabled, has_password: false, recovery_codes_left: 10 } };
    },
    loadUserData: async () => {}
  })
}));
vi.mock("@/utils/oidc", async (original) => ({
  ...(await original<object>()),
  confirmWithProvider: () => confirmWithProvider()
}));
vi.mock("@/services/api", async (original) => ({
  ...(await original<object>()),
  apiPost: (path: string, body: unknown) => apiPost(path, body)
}));

function open(fragment: string): void {
  history.replaceState(null, "", `/settings/security${fragment}`);
  page = mount(TwoFactor, { target: document.body, props: { provider: "Acme ID" } });
  flushSync();
}

const button = (text: string) => [...document.querySelectorAll("button")].find((b) => b.textContent?.trim() === text);

/** Opens the window, which asks for the code only, and confirms it */
async function turnOff(code: string): Promise<void> {
  button("Turn off")!.click();
  flushSync();
  expect(document.querySelector('input[type="password"]')).toBeNull();
  const input = document.querySelector<HTMLInputElement>('input[name="two-factor-code"]')!;
  input.value = code;
  input.dispatchEvent(new Event("input", { bubbles: true }));
  flushSync();
  document.querySelector("dialog form")!.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
  await settle();
}

beforeEach(() => {
  enabled = true;
  apiPost.mockReset();
  confirmWithProvider.mockReset();
});

afterEach(() => {
  unmount(page);
  document.body.innerHTML = "";
  history.replaceState(null, "", "/");
});

it("asks an account without a password to confirm through the provider", () => {
  open("");

  expect(document.querySelector("input")).toBeNull();
  expect(button("Turn off")).toBeUndefined();
  expect(button("Create new codes")).toBeUndefined();
  button("Confirm with Acme ID")!.click();
  expect(confirmWithProvider).toHaveBeenCalledOnce();
});

it("does not speak of a password that the account does not have", () => {
  enabled = false;
  open("");

  expect(document.body.textContent).not.toContain("Your password is enough");
  expect(button("Confirm with Acme ID")).toBeDefined();
});

it("sends the confirmation in place of a password", async () => {
  open("#oidc=proof-1");
  expect(location.hash).toBe("");

  await turnOff("123456");

  expect(apiPost).toHaveBeenCalledExactlyOnceWith("/auth/2fa/disable", { confirmation: "proof-1", code: "123456" });
});

it("asks to confirm again when the confirmation has expired", async () => {
  apiPost.mockRejectedValueOnce(new ApiError(400, "x", "oidc_confirm_expired"));
  open("#oidc=proof-1");

  await turnOff("123456");

  expect(button("Confirm with Acme ID")).toBeDefined();
});

it("tells that the confirmation did not work", () => {
  open("#error=failed&request=AB12CD34");

  expect(document.body.textContent).toContain("The confirmation did not work. Try again. Request number AB12CD34.");
});

it("offers a password when the provider cannot confirm anybody", () => {
  open("#error=no_auth_time&request=AB12CD34");

  expect(document.body.textContent).toContain("Set a password with the link by email");
  expect(document.querySelector('a[href="/auth/password/forgot"]')).not.toBeNull();
  expect(button("Confirm with Acme ID")).toBeUndefined();
});

it("does not show a text of the address as the request number", () => {
  open("#error=failed&request=Your%20account%20is%20blocked");

  expect(document.body.textContent).not.toContain("blocked");
});

it("sets 2FA up with the confirmation", async () => {
  enabled = false;
  apiPost.mockResolvedValueOnce({ data: { secret: "SECRET", qr_code: "data:image/png;base64,x" } });
  apiPost.mockResolvedValueOnce({ data: { recovery_codes: ["aaaaa-bbbbb"] } });
  open("#oidc=proof-1");

  pageForm()!.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
  await settle();
  const input = document.querySelector<HTMLInputElement>('input[name="two-factor-code"]')!;
  input.value = "123 456";
  input.dispatchEvent(new Event("input", { bubbles: true }));
  flushSync();
  pageForm()!.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
  await settle();

  expect(apiPost.mock.calls).toEqual([
    ["/auth/2fa/setup", { confirmation: "proof-1" }],
    ["/auth/2fa/enable", { confirmation: "proof-1", code: "123456" }]
  ]);
});
