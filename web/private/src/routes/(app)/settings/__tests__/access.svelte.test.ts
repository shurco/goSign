import { createRawSnippet, mount, unmount } from "svelte";
import { afterEach, expect, it, vi } from "vitest";
import { useCurrentUser } from "@/composables/useCurrentUser.svelte";
import Layout from "../+layout.svelte";
import { profile, settle } from "./answers";

const address = vi.hoisted(() => ({ url: new URL("http://localhost/settings") }));
const logout = vi.fn();
let me: ReturnType<typeof profile>;
let page: ReturnType<typeof mount>;

vi.mock("$app/state", () => ({ page: address }));
vi.mock("@/services/api", async (original) => ({
  ...(await original<object>()),
  apiGet: async () => {
    if (!me) {
      throw new Error("no answer");
    }
    return { data: me };
  }
}));
vi.mock("@/utils/auth", async (original) => ({
  ...(await original<object>()),
  logout: () => logout()
}));

/** The page of the section: it is mounted only if the layout lets it in. */
const children = createRawSnippet(() => ({ render: () => `<p id="section">the section</p>` }));

async function open(path: string, role: string, serverAdmin = false): Promise<void> {
  address.url = new URL(path, "http://localhost");
  me = profile(role, serverAdmin);
  await useCurrentUser().loadUserData();
  page = mount(Layout, { target: document.body, props: { children } });
  await settle();
}

afterEach(() => {
  unmount(page);
  document.body.innerHTML = "";
});

it.each([
  ["/settings/smtp", "owner"],
  ["/settings/webhooks", "member"],
  ["/settings/no-such-section", "owner"]
])("does not open %s for a %s", async (path, role) => {
  await open(path, role);

  expect(document.getElementById("section")).toBeNull();
  expect(document.querySelector("h1")?.textContent).toBe("No access");
});

it.each([
  ["/settings", "viewer", false],
  ["/settings/profile", "viewer", false],
  ["/settings/smtp", "viewer", true]
])("opens %s", async (path, role, serverAdmin) => {
  await open(path, role, serverAdmin);

  expect(document.getElementById("section")).not.toBeNull();
});

it("names the section and lists the others beside it", async () => {
  await open("/settings/webhooks", "owner");

  expect(document.querySelector("h1")?.textContent).toBe("Webhooks");
  expect(document.querySelector('nav a[aria-current="page"]')?.getAttribute("href")).toBe("/settings/webhooks");
  expect(document.querySelector('nav a[href="/settings/smtp"]')).toBeNull();
});

it("lets the user sign out when the profile does not load", async () => {
  vi.spyOn(console, "error").mockImplementation(() => {});
  window.dispatchEvent(new CustomEvent("firmisto:clear-admin-cache"));
  me = undefined as unknown as typeof me;
  await useCurrentUser().loadUserData();
  page = mount(Layout, { target: document.body, props: { children } });
  await settle();

  [...document.querySelectorAll("button")]
    .find((button) => button.textContent?.trim() === "Sign out of the account")!
    .click();

  expect(logout).toHaveBeenCalledOnce();
});
