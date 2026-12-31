import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { setLocale } from "@/i18n/index.svelte";
import { field, form } from "./form";
import * as router from "./history.svelte";
import { close, open } from "./page";

vi.mock("$app/navigation", () => import("./history.svelte"));
vi.mock("$app/state", async () => ({ page: (await import("./history.svelte")).screen }));

const data = {
  state: "sent",
  title: "Agreement",
  sender: { organization: "Studio" },
  me: { state: "signed", role_id: "r1", name: "Mira", signed_at: "2026-12-31T15:59:00Z" },
  form: form(field("city")),
  timezone: "Asia/Tokyo"
};

beforeEach(() => {
  vi.useFakeTimers();
  vi.stubEnv("TZ", "Europe/Berlin");
  setLocale("en");
  router.reset();
  vi.stubGlobal("fetch", () => Promise.resolve(new Response(JSON.stringify({ data }))));
});

afterEach(() => {
  close();
  vi.unstubAllEnvs();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

it("says when the document was signed by the clock of the device", async () => {
  await open();
  expect(document.body.textContent).toMatch(/4:59.PM GMT\+1/);
});
