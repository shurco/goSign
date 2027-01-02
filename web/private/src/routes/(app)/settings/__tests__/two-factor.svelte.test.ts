import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ApiError } from "@/services/api";
import TwoFactor from "../security/TwoFactor.svelte";
import { pageForm, settle } from "./answers";

let enabled = false;
let left = 10;
const apiPost = vi.fn(async (_path: string, _body: unknown): Promise<unknown> => ({}));
const save = vi.fn();
let page: ReturnType<typeof mount>;

vi.mock("@/composables/useCurrentUser.svelte", () => ({
  useCurrentUser: () => ({
    get profile() {
      return { user: { two_factor: enabled, recovery_codes_left: left } };
    },
    loadUserData: async () => {}
  })
}));
vi.mock("@/services/api", async (original) => ({
  ...(await original<object>()),
  apiPost: (path: string, body: unknown) => apiPost(path, body)
}));
vi.mock("@/utils/file", () => ({ save: (blob: Blob, name: string) => save(blob, name) }));

function type(name: string, value: string): void {
  const input = document.querySelector<HTMLInputElement>(`input[name="${name}"]`)!;
  input.value = value;
  input.dispatchEvent(new Event("input", { bubbles: true }));
  flushSync();
}

async function submit(): Promise<void> {
  pageForm()!.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
  await settle();
}

function press(text: string): void {
  [...document.querySelectorAll("button")].find((button) => button.textContent?.trim() === text)!.click();
  flushSync();
}

/** Both factors in the window that asks for them, and its button */
async function prove(password: string, code: string): Promise<void> {
  type("two-factor-password", password);
  type("two-factor-code", code);
  document.querySelector("dialog form")!.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
  await settle();
}

function open(on: boolean): void {
  enabled = on;
  page = mount(TwoFactor, { target: document.body });
  flushSync();
}

beforeEach(() => {
  left = 10;
  apiPost.mockReset();
  save.mockReset();
});

afterEach(() => {
  unmount(page);
  document.body.innerHTML = "";
});

it("turns 2FA on with the QR code and shows the recovery codes once", async () => {
  apiPost.mockResolvedValueOnce({ data: { secret: "SECRET", qr_code: "data:image/png;base64,x" } });
  apiPost.mockResolvedValueOnce({ data: { recovery_codes: ["aaaaa-bbbbb", "ccccc-ddddd"] } });
  open(false);

  type("two-factor-password", "old-secret");
  await submit();
  expect(document.querySelector("img")?.getAttribute("src")).toBe("data:image/png;base64,x");
  expect(document.body.textContent).toContain("SECRET");

  type("two-factor-code", "123 456");
  await submit();

  expect(apiPost.mock.calls).toEqual([
    ["/auth/2fa/setup", { password: "old-secret" }],
    ["/auth/2fa/enable", { password: "old-secret", code: "123456" }]
  ]);
  expect(document.querySelectorAll("li")).toHaveLength(2);

  press("Download");
  expect(save).toHaveBeenCalledExactlyOnceWith(expect.any(Blob), "firmisto-recovery-codes.txt");

  press("Done");
  expect(document.body.textContent).not.toContain("aaaaa-bbbbb");
});

it("turns 2FA off with the password and a code", async () => {
  open(true);

  press("Turn off");
  await prove("old-secret", "aaaaa-bbbbb");

  expect(apiPost).toHaveBeenCalledExactlyOnceWith("/auth/2fa/disable", { password: "old-secret", code: "aaaaa-bbbbb" });
  expect(document.querySelector("dialog")).toBeNull();
});

it("empties a wrong code, says so and keeps the window open", async () => {
  apiPost.mockRejectedValueOnce(new ApiError(400, "refused", "invalid_2fa_code"));
  open(true);

  press("Turn off");
  await prove("old-secret", "000000");

  expect(document.querySelector('dialog [role="alert"]')).not.toBeNull();
  expect(document.querySelector<HTMLInputElement>('input[name="two-factor-code"]')!.value).toBe("");
});

it("makes new recovery codes with both factors and shows them", async () => {
  apiPost.mockResolvedValueOnce({ data: { recovery_codes: ["eeeee-fffff"] } });
  open(true);

  press("Create new codes");
  await prove("old-secret", "123 456");

  expect(apiPost).toHaveBeenCalledExactlyOnceWith("/auth/2fa/recovery-codes", {
    password: "old-secret",
    code: "123456"
  });
  expect(document.body.textContent).toContain("eeeee-fffff");
});

it.each([
  [10, false],
  [4, false],
  [3, true],
  [0, true]
])("with %i codes left asks for new ones: %s", (count, asks) => {
  left = count;
  open(true);

  expect(document.body.textContent).toContain(`Recovery codes: ${count} of 10 left`);
  expect(document.body.textContent!.includes("Few recovery codes are left")).toBe(asks);
});
