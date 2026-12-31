// The editor of a template in a window of a phone.
import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { setLocale } from "@/i18n/index.svelte";
import { useCurrentUser } from "@/composables/useCurrentUser.svelte";
import TemplateEditor from "./TemplateEditor.svelte";
import { field, form } from "./testing";

vi.mock("$app/state", () => ({ page: { url: new URL("http://localhost/templates/t1/edit") } }));
vi.mock("$app/navigation", () => ({ goto: vi.fn() }));

let shown: ReturnType<typeof mount>;

const template = (fields = [] as ReturnType<typeof field>[]) => ({
  id: "t1",
  name: "Lease",
  content: form(fields),
  revision: 1,
  documents: []
});

function open(fields?: ReturnType<typeof field>[]): void {
  shown = mount(TemplateEditor, { target: document.body, props: { template: template(fields) } });
  flushSync();
}

const button = (text: string) =>
  [...document.querySelectorAll("button")].find((found) => found.textContent?.trim() === text)!;

/** A type of the strip: its key for a keyboard stands after the word */
const type = () => document.querySelector<HTMLButtonElement>('[data-types] button[aria-keyshortcuts="S"]')!;

/** A finger taps the first page */
function tap(): void {
  const page = document.querySelector<HTMLElement>("[data-page]")!;
  page.getBoundingClientRect = () => new DOMRect(0, 0, 360, 509);
  const at = {
    bubbles: true,
    pointerType: "touch",
    pointerId: 1,
    isPrimary: true,
    button: 0,
    clientX: 180,
    clientY: 250
  };
  page.dispatchEvent(new PointerEvent("pointerdown", at));
  page.dispatchEvent(new PointerEvent("pointerup", at));
  flushSync();
}

const boxes = () => document.querySelectorAll("[data-page] [data-field]").length;

beforeEach(() => {
  setLocale("en");
  vi.stubGlobal("matchMedia", (query: string) => ({
    matches: query.includes("max-width"),
    media: query,
    addEventListener: () => {},
    removeEventListener: () => {}
  }));
  vi.stubGlobal("fetch", () => Promise.resolve(new Response("{}")));
  useCurrentUser();
});

afterEach(() => {
  unmount(shown);
  document.body.innerHTML = "";
  vi.unstubAllGlobals();
});

it("places the chosen type with one tap on a page", () => {
  open();
  type().click();
  flushSync();
  expect(document.body.textContent).toContain("Signature: tap the page");
  tap();

  expect(boxes()).toBe(1);
  expect(type().getAttribute("aria-pressed")).toBe("false");
});

it("makes nothing with a tap while no type is chosen", () => {
  open();
  tap();

  expect(boxes()).toBe(0);
});

it("promises a phone nothing that it does not have", () => {
  open();
  const text = document.body.textContent!;

  expect(text).not.toMatch(/drag|draw a frame|click/i);
  expect(text).toContain("choose a type below and tap the page");
});

it("offers to place a field that has no place yet", () => {
  open([field("a", "text", { places: [] })]);

  expect(button("Put on a page")).toBeDefined();
});
