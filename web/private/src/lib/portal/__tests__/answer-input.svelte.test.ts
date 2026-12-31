import { flushSync } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { setLocale } from "@/i18n/index.svelte";
import { field, form } from "./form";
import * as router from "./history.svelte";
import { close, open, tap, type } from "./page";

vi.mock("$app/navigation", () => import("./history.svelte"));
vi.mock("$app/state", async () => ({ page: (await import("./history.svelte")).screen }));

const data = {
  state: "sent",
  title: "Agreement",
  sender: { organization: "Studio" },
  me: { state: "invited", role_id: "r1", name: "Mira", email: "mira@example.test" },
  form: form(field("city"), field("note", "text", { read_only: true, default: "Fixed" })),
  consent: { version: "v1", texts: { en: "I agree" } }
};

const input = () => document.querySelector<HTMLInputElement>("#question input")!;

beforeEach(() => {
  vi.useFakeTimers();
  setLocale("en");
  router.reset();
  vi.stubGlobal("fetch", () => Promise.resolve(new Response(JSON.stringify({ data }))));
});

afterEach(() => {
  close();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

it("puts the cursor into the framed field of a question", async () => {
  await open();
  await tap("Start");
  expect(document.activeElement).toBe(input());
  expect(input().closest(".field")!.classList).not.toContain("large");
});

it("does not go on by a key that is held down", async () => {
  await open();
  await tap("Start");
  const held = new KeyboardEvent("keydown", { key: "Enter", repeat: true, bubbles: true, cancelable: true });
  input().dispatchEvent(held);
  expect(held.defaultPrevented).toBe(true);
});

it("says on the review which answers can be changed", async () => {
  await open();
  await tap("Start");
  type("Berlin");
  await tap("Next");
  flushSync();
  const rows = [...document.querySelectorAll("li .row")].map((row) => row.textContent!.includes("Change"));
  expect(rows).toEqual([true, false]);
});
