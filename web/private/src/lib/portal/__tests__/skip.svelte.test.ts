import { flushSync } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { setLocale } from "@/i18n/index.svelte";
import { field, form } from "./form";
import * as router from "./history.svelte";
import { close, open, tap } from "./page";

vi.mock("$app/navigation", () => import("./history.svelte"));
vi.mock("$app/state", async () => ({ page: (await import("./history.svelte")).screen }));
vi.mock("../stroke", async (original) => ({
  ...(await original<typeof import("../stroke")>()),
  typedPng: () => Promise.resolve("data:image/png;base64,AAAA")
}));

const asked = field("sig", "signature", { required: false });
asked.look.methods = ["typed"];
const data = {
  state: "sent",
  title: "Agreement",
  sender: { organization: "Studio" },
  me: { state: "invited", role_id: "r1", name: "Mira", email: "mira@example.test" },
  form: form(asked),
  consent: { version: "v1", texts: { en: "I agree" } }
};

let signed = "";

beforeEach(() => {
  vi.useFakeTimers();
  setLocale("en");
  router.reset();
  vi.stubGlobal("fetch", (url: string, init?: RequestInit) => {
    if (url.endsWith("/complete")) {
      signed = String(init!.body);
    }
    return Promise.resolve(new Response(JSON.stringify({ data })));
  });
});

afterEach(() => {
  close();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

it("signs nothing into a signature that was skipped", async () => {
  await open();
  await tap("Start");
  await tap("Skip");
  document.querySelector<HTMLInputElement>('input[type="checkbox"]')!.click();
  flushSync();
  await tap("Sign the document");
  expect(JSON.parse(signed).values.sig).toBe("");
});
