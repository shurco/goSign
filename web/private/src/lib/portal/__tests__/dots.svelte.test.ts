import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { setLocale } from "@/i18n/index.svelte";
import { field, form } from "./form";
import * as router from "./history.svelte";
import { click, close, heading, open, tap, type } from "./page";

vi.mock("$app/navigation", () => import("./history.svelte"));
vi.mock("$app/state", async () => ({ page: (await import("./history.svelte")).screen }));

const when = [{ field_id: "a", op: "equals" as const, value: "hide" }];
const last = field("e", "text", { rules: [{ action: "hide", match: "all", when }] });
const data = {
  state: "sent",
  title: "Agreement",
  sender: { organization: "Studio" },
  me: { state: "invited", role_id: "r1", name: "Mira", email: "mira@example.test" },
  form: form(field("a"), field("b"), field("c"), field("d"), last)
};

const dots = () => [...document.querySelectorAll<HTMLButtonElement>("nav button")];
const labels = () => dots().map((dot) => dot.getAttribute("aria-label"));
const input = () => document.querySelector("input")!;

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

it("opens any question without a check and keeps the answers", async () => {
  await open();
  await tap("Start");
  await click(dots()[4]);
  expect(heading()).toBe("e");
  type("five");
  await click(dots()[0]);
  expect(heading()).toBe("a");
  expect(labels()[4]).toBe("Question 5, answered");
  expect(dots()[0].getAttribute("aria-current")).toBe("step");
  await click(dots()[4]);
  expect(input().value).toBe("five");
});

it("has no mark for a question that a condition hides", async () => {
  await open();
  await tap("Start");
  expect(dots()).toHaveLength(5);
  type("hide");
  expect(dots()).toHaveLength(4);
});
