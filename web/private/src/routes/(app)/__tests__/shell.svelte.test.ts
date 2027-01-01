import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { useShell, type ShellScreen } from "@/composables/useShell.svelte";
import Layout from "../+layout.svelte";
import { permissionsOf } from "@/utils/__tests__/permissions";

const address = vi.hoisted(() => ({ url: new URL("http://localhost/documents") }));
let role: string;
let shell: ReturnType<typeof mount>;
let drop: (() => void) | undefined;

vi.mock("$app/state", () => ({ page: address }));
vi.mock("$app/navigation", () => ({ afterNavigate: () => {} }));
vi.mock("@/services/api", async (original) => ({
  ...(await original<typeof import("@/services/api")>()),
  apiGet: async () => ({
    data: {
      user: {},
      organization: { id: "o1", name: "Studio", role, personal: false },
      server_admin: false,
      permissions: permissionsOf(role)
    }
  })
}));

async function open(path: string, as = "member"): Promise<void> {
  address.url = new URL(path, "http://localhost");
  role = as;
  shell = mount(Layout, { target: document.body });
  await new Promise((resolve) => setTimeout(resolve));
  flushSync();
}

/** What a page does when it starts. */
function screen(settings: ShellScreen): void {
  drop = $effect.root(() => useShell(() => settings));
  flushSync();
}

const bar = () => document.querySelector("header")!;
const dock = () => document.querySelector("nav.dock");
const action = () => bar().querySelector<HTMLAnchorElement>(".action a");
const currentOf = (root: string) =>
  [...document.querySelectorAll(`${root} [aria-current="page"]`)].map((link) => link.getAttribute("href"));

beforeEach(() => {
  drop = undefined;
});

afterEach(() => {
  drop?.();
  unmount(shell);
  document.body.innerHTML = "";
});

it("puts the link to the content first", async () => {
  await open("/documents");

  const first = document.querySelector("a, button")!;
  expect(first.getAttribute("href")).toBe("#content");
  expect(document.getElementById("content")?.tagName).toBe("MAIN");
});

it.each([
  ["/documents", "/documents"],
  ["/documents/s1", "/documents"],
  ["/templates/t1/edit", "/templates"],
  ["/settings/smtp", "/settings"],
  ["/organizations/o1", "/organizations"]
])("marks the section of %s", async (path, section) => {
  await open(path);

  expect(currentOf("header")).toEqual([section]);
  expect(currentOf("nav.dock")).toEqual(section === "/organizations" ? [] : [section]);
});

it("shows the organization", async () => {
  await open("/documents");

  expect(bar().querySelector(".org")?.textContent?.trim()).toBe("Studio");
});

it.each(["/documents", "/documents/s1"])("offers to send a document on %s", async (path) => {
  await open(path);

  expect(action()?.getAttribute("href")).toBe("/documents/new");
});

it.each([
  ["a viewer", "/documents", "viewer"],
  ["the send page itself", "/documents/new", "member"],
  ["another section", "/templates/t1/edit", "member"]
])("does not offer it to %s", async (_case, path, as) => {
  await open(path, as);

  expect(action()).toBeNull();
});

it("does what the screen asks and forgets it after the screen", async () => {
  await open("/documents");
  screen({ tone: "red", action: null, back: { href: "/documents", label: "Documents" }, dock: false });

  expect(bar().dataset.tone).toBe("red");
  expect(action()).toBeNull();
  expect(bar().querySelector(".back")?.getAttribute("href")).toBe("/documents");
  expect(dock()).toBeNull();

  drop?.();
  drop = undefined;
  flushSync();

  expect(bar().dataset.tone).toBe("plain");
  expect(action()).not.toBeNull();
  expect(bar().querySelector(".back")).toBeNull();
  expect(dock()).not.toBeNull();
});

it("runs the button of the screen", async () => {
  const onclick = vi.fn();
  await open("/templates");
  screen({ action: { label: "New template", onclick } });

  bar().querySelector<HTMLButtonElement>(".action button")!.click();

  expect(onclick).toHaveBeenCalledOnce();
});
