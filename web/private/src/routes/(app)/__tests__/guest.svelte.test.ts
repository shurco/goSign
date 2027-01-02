import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import Layout from "../+layout.svelte";
import { permissionsOf } from "@/utils/__tests__/permissions";

const address = vi.hoisted(() => ({ url: new URL("http://localhost/verify") }));
let asked: string[];
let shell: ReturnType<typeof mount>;

vi.mock("$app/state", () => ({ page: address }));
vi.mock("$app/navigation", () => ({ afterNavigate: () => {} }));
vi.mock("@/services/api", async (original) => ({
  ...(await original<typeof import("@/services/api")>()),
  apiGet: async (path: string) => {
    asked.push(path);
    const organization = { id: "o1", name: "Studio", role: "member" };
    return { data: { user: {}, organization, permissions: permissionsOf("member") } };
  }
}));

async function open(): Promise<void> {
  shell = mount(Layout, { target: document.body });
  await new Promise((resolve) => setTimeout(resolve));
  flushSync();
}

beforeEach(() => {
  asked = [];
  localStorage.clear();
});

afterEach(() => {
  unmount(shell);
  localStorage.clear();
  document.body.innerHTML = "";
});

it("shows a guest a bar without the sections of the cabinet", async () => {
  await open();

  expect(document.querySelector("header")?.textContent).toContain("Firmisto");
  expect(document.querySelectorAll("nav, a")).toHaveLength(0);
  expect(asked).toEqual([]);
});

it("shows the cabinet to who is signed in", async () => {
  localStorage.setItem("firmisto_session", "u1 o1");
  await open();

  expect(document.querySelector('a[href="/documents"]')).not.toBeNull();
});

it("turns into the guest bar when the session ends", async () => {
  localStorage.setItem("firmisto_session", "u1 o1");
  await open();

  localStorage.removeItem("firmisto_session");
  window.dispatchEvent(new CustomEvent("firmisto:clear-admin-cache"));
  flushSync();

  expect(document.querySelectorAll("nav")).toHaveLength(0);
});
