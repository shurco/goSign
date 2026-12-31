import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { setLocale } from "@/i18n/index.svelte";
import { field, form } from "./form";
import * as router from "./history.svelte";
import { close, open, tap, type } from "./page";

vi.mock("$app/navigation", () => import("./history.svelte"));
vi.mock("$app/state", async () => ({ page: (await import("./history.svelte")).screen }));
// jsdom has no canvas: the typed name becomes a picture at once
vi.mock("../stroke", async (original) => ({
  ...(await original<typeof import("../stroke")>()),
  typedPng: () => Promise.resolve("data:image/png;base64,AAAA")
}));

let sent: Record<string, string>[] = [];

function serve(showId: boolean): void {
  const sign = field("sign", "signature");
  const data = {
    state: "sent",
    title: "Agreement",
    sender: { organization: "Studio" },
    me: { state: "invited", role_id: "r1", name: "Mira", email: "mira@example.test" },
    form: form({ ...sign, look: { ...sign.look, methods: ["typed"], show_id: showId } }),
    consent: { version: "v1", texts: { en: "I agree" } }
  };
  vi.stubGlobal("fetch", (url: string, init?: RequestInit) => {
    if (url.endsWith("/complete")) {
      sent.push(JSON.parse(String(init!.body)).values);
      return Promise.reject(new TypeError("offline"));
    }
    return Promise.resolve(new Response(JSON.stringify({ data })));
  });
}

const shown = () => /Signature ID: (SIG-[0-9A-F]{8})/.exec(document.body.textContent!)?.[1];

beforeEach(() => {
  vi.useFakeTimers();
  setLocale("en");
  router.reset();
  sent = [];
});

afterEach(() => {
  close();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

it("shows the number that is sent, and keeps it", async () => {
  serve(true);
  await open();
  await tap("Start");
  const number = shown();
  expect(number).toBeDefined();
  type("");
  expect(shown()).toBeUndefined();
  type("Mira K");
  await vi.advanceTimersByTimeAsync(0);
  expect(shown()).toBe(number);
  await tap("Next");
  document.querySelector<HTMLInputElement>('input[type="checkbox"]')!.click();
  await tap("Sign the document");
  await tap("Sign the document");
  expect(sent.map((values) => values.sign_signature_id)).toEqual([number, number]);
});

it("shows no number when the field hides it", async () => {
  serve(false);
  await open();
  await tap("Start");
  expect(document.body.textContent).not.toContain("SIG-");
});
