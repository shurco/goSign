import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { setLocale } from "@/i18n/index.svelte";
import Layout from "../+layout.svelte";

type Navigation = { from: { route: { id: string } }; to: { route: { id: string } } };

let navigate: (navigation: Navigation) => void;
let layout: ReturnType<typeof mount>;

vi.mock("$app/navigation", () => ({
  goto: vi.fn(),
  beforeNavigate: vi.fn(),
  afterNavigate: vi.fn(),
  onNavigate: (callback: typeof navigate) => (navigate = callback)
}));
vi.mock("virtual:svg-icons-register", () => ({}));

const go = (from: string, to: string) => navigate({ from: { route: { id: from } }, to: { route: { id: to } } });

beforeEach(() => {
  setLocale("ru");
  layout = mount(Layout, { target: document.body });
  flushSync();
});

afterEach(() => {
  unmount(layout);
  setLocale("en");
});

it("tells the document the language at the start and after a change", () => {
  expect(document.documentElement.lang).toBe("ru");

  setLocale("de");
  flushSync();
  expect(document.documentElement.lang).toBe("de");
});

it("does not leave the title of a page on the next page, and keeps it while the page stays", () => {
  document.title = "Templates · goSign";
  go("/templates", "/templates"); // only the query of the address changes
  expect(document.title).toBe("Templates · goSign");

  go("/templates", "/documents");
  expect(document.title).toBe("goSign");
});
