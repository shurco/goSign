import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { setLocale } from "@/i18n/index.svelte";
import ErrorScreen from "../ErrorScreen.svelte";
import { permissionsOf } from "@/utils/__tests__/permissions";

const apiGet = vi.hoisted(() => vi.fn());

vi.mock("$app/state", () => ({ page: { url: new URL("http://localhost/nothing-here") } }));
vi.mock("$app/navigation", () => ({ afterNavigate: vi.fn(), goto: vi.fn() }));
vi.mock("@/services/api", async (original) => ({
  ...(await original<typeof import("@/services/api")>()),
  apiGet
}));

let shown: ReturnType<typeof mount> | undefined;

function open(status: number): void {
  shown = mount(ErrorScreen, { target: document.body, props: { status } });
  flushSync();
}

const link = (href: string) => document.querySelector(`.error a[href="${href}"]`);

beforeEach(() => {
  setLocale("en");
  localStorage.clear();
  apiGet.mockReset().mockResolvedValue({
    data: { user: {}, organization: { name: "Studio", role: "member" }, permissions: permissionsOf("member") }
  });
});

afterEach(() => {
  unmount(shown!);
  shown = undefined;
  document.body.innerHTML = "";
});

it("shows a signed-in user 404 inside the cabinet, with the organization and the ways out", async () => {
  localStorage.setItem("firmisto_session", "u1 o1");
  open(404);

  await vi.waitFor(() => expect(document.body.textContent).toContain("You are in Studio now."));
  expect(document.querySelector('svg[aria-label="404"]')).not.toBeNull();
  expect(document.querySelector("nav")).not.toBeNull();
  expect(link("/documents")).not.toBeNull();
  expect(link("/organizations")).not.toBeNull();
});

it("shows a visitor 404 without the cabinet and without asking the server", () => {
  open(404);

  expect(document.querySelector("nav")).toBeNull();
  expect(link("/auth/signin")).not.toBeNull();
  expect(link("/documents")).toBeNull();
  expect(apiGet).not.toHaveBeenCalled();
});

it("tells of another error when it happened and offers to try again", () => {
  open(500);

  expect(document.querySelector("h1")?.textContent).toBe("The page did not open");
  expect(document.body.textContent).toMatch(/tell your administrator the time: \S+/);
  expect(document.querySelector("button")?.textContent?.trim()).toBe("Try again");
  expect(document.querySelector('[aria-label="404"]')).toBeNull();
});
