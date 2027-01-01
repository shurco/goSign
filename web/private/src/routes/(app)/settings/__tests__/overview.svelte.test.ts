import { mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { useCurrentUser } from "@/composables/useCurrentUser.svelte";
import { ApiError } from "@/services/api";
import Overview from "../+page.svelte";
import { answers, profile, settle } from "./answers";

const apiGet = vi.fn(async (path: string): Promise<{ data: unknown }> => ({ data: server[path] }));
const logout = vi.fn();
let server: Record<string, unknown>;
let page: ReturnType<typeof mount>;

vi.mock("@/services/api", async (original) => ({
  ...(await original<object>()),
  apiGet: (path: string) => apiGet(path)
}));
vi.mock("@/utils/auth", async (original) => ({
  ...(await original<object>()),
  logout: () => logout()
}));

async function open(role = "owner", serverAdmin = false, members = 1): Promise<void> {
  server = { ...answers(members), "/users/me": profile(role, serverAdmin) };
  await useCurrentUser().loadUserData();
  apiGet.mockClear();
  page = mount(Overview, { target: document.body });
  await settle();
}

const section = (id: string) => document.querySelector(`[data-section="${id}"]`);
const title = () => document.querySelector("h1")!.textContent?.trim();
const step = () => document.querySelector("[data-tone] a[href]")?.getAttribute("href");

beforeEach(() => {
  vi.spyOn(console, "error").mockImplementation(() => {});
  logout.mockClear();
});

afterEach(() => {
  unmount(page);
  vi.restoreAllMocks();
  document.body.innerHTML = "";
});

it("gives a member the account only, without a step and without a request", async () => {
  await open("member");

  expect([...document.querySelectorAll("[data-section]")].map((li) => li.getAttribute("data-section"))).toEqual([
    "profile",
    "security"
  ]);
  expect(title()).toBe("Settings");
  expect(apiGet).not.toHaveBeenCalled();
});

it("does not speak of a password that the account does not have", async () => {
  const me = profile("member");
  server = { "/users/me": { ...me, user: { ...me.user, has_password: false } } };
  await useCurrentUser().loadUserData();
  page = mount(Overview, { target: document.body });
  await settle();

  expect(section("security")?.textContent).toContain("Sign-in without a password");
});

it("asks the administrator of the server for the mail first", async () => {
  await open("owner", true);
  expect(title()).toBe("You are alone here");
  unmount(page);

  server = { ...answers(), "/users/me": profile("owner", true) };
  (server["/server/settings"] as { email: object }).email = {};
  page = mount(Overview, { target: document.body });
  await settle();

  expect(title()).toBe("Emails are not going out");
  expect(step()).toBe("/settings/smtp");
  expect(section("smtp")?.textContent).toContain("Not configured");
});

it("tells that all is set", async () => {
  await open("owner", true, 3);

  expect(title()).toBe("All set");
  expect(section("team")?.textContent).toContain("3 people");
  expect(section("webhooks")?.textContent).toContain("Active: 1 of 2");
});

it("offers to retry a section that did not answer, the others work", async () => {
  apiGet.mockImplementation(async (path) => {
    if (path === "/settings/webhooks") {
      throw new ApiError(500, "down", "internal");
    }
    return { data: server[path] };
  });
  await open("owner", false, 2);

  expect(section("webhooks")?.textContent).toContain("Could not load.");
  expect(section("emails")?.textContent).toContain("1 own text");

  apiGet.mockImplementation(async (path) => ({ data: server[path] }));
  section("webhooks")!.querySelector("button")!.click();
  await settle();

  expect(section("webhooks")?.textContent).toContain("Active: 1 of 2");
});

it("signs out", async () => {
  await open("viewer");

  [...document.querySelectorAll("button")].find((b) => b.textContent?.trim() === "Sign out of the account")!.click();

  expect(logout).toHaveBeenCalledOnce();
});
