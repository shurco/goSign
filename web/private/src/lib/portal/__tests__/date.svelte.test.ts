import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { setLocale } from "@/i18n/index.svelte";
import { field, form } from "./form";
import * as router from "./history.svelte";
import { close, open, tap, type } from "./page";

const input = () => document.querySelector("input")!;

vi.mock("$app/navigation", () => import("./history.svelte"));
vi.mock("$app/state", async () => ({ page: (await import("./history.svelte")).screen }));

const day = field("day", "date");
const data = {
  state: "sent",
  title: "Agreement",
  sender: { organization: "Studio" },
  me: { state: "invited", role_id: "r1", name: "Mira", email: "mira@example.test" },
  form: form({ ...day, look: { ...day.look, format: "MMMM D, YYYY" } })
};

beforeEach(() => {
  vi.useFakeTimers();
  vi.stubEnv("TZ", "Pacific/Auckland"); // the day of the device is not the one of the form
  setLocale("en");
  router.reset();
  vi.stubGlobal("fetch", () => Promise.resolve(new Response(JSON.stringify({ data }))));
});

afterEach(() => {
  close();
  vi.unstubAllGlobals();
  vi.unstubAllEnvs();
  vi.useRealTimers();
});

it("shows under the input how the chosen date will stand in the document", async () => {
  await open();
  await tap("Start");
  expect(document.body.textContent).not.toContain("2026");
  type("2026-07-28");
  expect(document.body.textContent).toContain("July 28, 2026");
});

it.each(["2026-03-09T23:59:00", "2026-03-10T00:01:00"])("puts the local day of the device at %s", async (moment) => {
  vi.setSystemTime(new Date(moment)); // without a zone: the time of the device
  await open();
  await tap("Start");
  await tap("Next");
  expect(document.body.textContent).toContain("Answer this question");
  await tap("Today");
  expect(input().value).toBe(moment.slice(0, 10));
  expect(document.body.textContent).not.toContain("Answer this question");
  await tap("Next");
  expect(document.body.textContent).toContain("All correct?");
});
