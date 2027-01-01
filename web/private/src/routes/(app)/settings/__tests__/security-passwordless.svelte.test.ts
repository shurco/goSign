import { flushSync, mount, unmount } from "svelte";
import { afterEach, expect, it, vi } from "vitest";
import Security from "../security/+page.svelte";
import { settle } from "./answers";

vi.mock("$app/navigation", () => ({ beforeNavigate: vi.fn(), goto: vi.fn() }));
vi.mock("@/composables/useCurrentUser.svelte", () => ({
  useCurrentUser: () => ({
    profile: { user: { two_factor: false, has_password: false, recovery_codes_left: 0 } },
    loadUserData: async () => {}
  })
}));
vi.mock("@/services/api", async (original) => ({
  ...(await original<object>()),
  apiGet: async () => ({ data: { items: [], next_cursor: "" } })
}));

let page: ReturnType<typeof mount>;

afterEach(() => {
  unmount(page);
  document.body.innerHTML = "";
});

it("asks an account without a password for no current one and offers to set one", async () => {
  page = mount(Security, { target: document.body });
  flushSync();
  await settle();

  expect(document.querySelector('input[type="password"]')).toBeNull();
  expect(document.body.textContent).toContain("The account has no password yet.");
  expect(document.querySelector('a[href="/auth/password/forgot"]')).not.toBeNull();
});
