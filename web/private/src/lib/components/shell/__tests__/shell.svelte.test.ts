import { flushSync, mount, unmount } from "svelte";
import type { AfterNavigate } from "$app/navigation";
import { afterEach, expect, it, vi } from "vitest";
import Shell from "../Shell.svelte";

const router = vi.hoisted(() => ({ after: (_: AfterNavigate): void => {} }));

vi.mock("$app/state", () => ({ page: { url: new URL("http://localhost/documents") } }));
vi.mock("$app/navigation", () => ({
  afterNavigate: (call: typeof router.after) => (router.after = call),
  goto: vi.fn()
}));
vi.mock("@/services/api", async (original) => ({
  ...(await original<typeof import("@/services/api")>()),
  apiGet: vi.fn(() => new Promise(() => {}))
}));

const target = (path: string) => ({ url: new URL(path, "http://localhost") });
const navigation = (fields: object) => fields as AfterNavigate;

let shell: ReturnType<typeof mount>;
afterEach(() => unmount(shell));

// An error here stops the router of SvelteKit, then every link loads the whole application
it("takes the first page, which has no address before it, and moves the next ones to their top", () => {
  shell = mount(Shell, { target: document.body });
  flushSync();
  const main = document.querySelector("main")!;

  expect(() =>
    router.after(navigation({ type: "enter", from: { url: null }, to: target("/documents") }))
  ).not.toThrow();

  main.scrollTop = 100;
  router.after(navigation({ type: "goto", from: target("/documents"), to: target("/documents?group=mine") }));
  expect(main.scrollTop).toBe(100);
  router.after(navigation({ type: "link", from: target("/documents"), to: target("/templates") }));
  expect(main.scrollTop).toBe(0);
});
