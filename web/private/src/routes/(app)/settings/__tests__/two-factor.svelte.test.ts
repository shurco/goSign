import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ApiError } from "@/services/api";
import TwoFactor from "../security/TwoFactor.svelte";
import { pageForm, settle } from "./answers";

let enabled = false;
const apiPost = vi.fn(async (_path: string, _body: unknown): Promise<unknown> => ({}));
const save = vi.fn();
let page: ReturnType<typeof mount>;

vi.mock("@/composables/useCurrentUser.svelte", () => ({
  useCurrentUser: () => ({
    get profile() {
      return { user: { two_factor: enabled } };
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

function open(on: boolean): void {
  enabled = on;
  page = mount(TwoFactor, { target: document.body });
  flushSync();
}

beforeEach(() => {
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
  expect(save).toHaveBeenCalledExactlyOnceWith(expect.any(Blob), "gosign-recovery-codes.txt");

  press("Done");
  expect(document.body.textContent).not.toContain("aaaaa-bbbbb");
});

it("turns 2FA off with the password and a code", async () => {
  open(true);

  type("two-factor-password", "old-secret");
  type("two-factor-code", "aaaaa-bbbbb");
  await submit();

  expect(apiPost).toHaveBeenCalledExactlyOnceWith("/auth/2fa/disable", { password: "old-secret", code: "aaaaa-bbbbb" });
});

it("empties a wrong code and says so", async () => {
  apiPost.mockRejectedValueOnce(new ApiError(400, "refused", "invalid_2fa_code"));
  open(true);

  type("two-factor-password", "old-secret");
  type("two-factor-code", "000000");
  await submit();

  expect(document.querySelector('[role="alert"]')).not.toBeNull();
  expect(document.querySelector<HTMLInputElement>('input[name="two-factor-code"]')!.value).toBe("");
});
