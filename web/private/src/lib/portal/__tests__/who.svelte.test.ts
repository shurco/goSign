import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { setLocale } from "@/i18n/index.svelte";
import { field, form } from "./form";
import * as router from "./history.svelte";
import { close, heading, open, tap } from "./page";

vi.mock("$app/navigation", () => import("./history.svelte"));
vi.mock("$app/state", async () => ({ page: (await import("./history.svelte")).screen }));

const serve = (me: object) => {
  const data = {
    state: "sent",
    title: "Agreement",
    sender: { organization: "Studio" },
    me: { state: "invited", role_id: "r1", ...me },
    form: form(field("city", "text", { required: false }))
  };
  vi.stubGlobal("fetch", () => Promise.resolve(new Response(JSON.stringify({ data }))));
};

const who = () => [...document.querySelectorAll(".who span")].map((found) => found.textContent);

beforeEach(() => {
  vi.useFakeTimers();
  setLocale("en");
  router.reset();
});

afterEach(() => {
  close();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

it("names the signer on the first screen, on a question and on the review", async () => {
  const both = ["Mira", "mira@example.test"];
  serve({ name: both[0], email: both[1] });
  await open();
  expect(who()).toEqual(both);
  await tap("Start");
  expect(heading()).toBe("city");
  expect(who()).toEqual(both);
  await tap("Skip");
  expect(heading()).toBe("All correct?");
  expect(who()).toEqual(both);
});

it("shows only what is known, and no empty line without both", async () => {
  serve({ email: "mira@example.test" });
  router.replaceState("", { portal: { step: "intro" } });
  await open();
  expect(who()).toEqual(["mira@example.test"]);
  close();
  serve({});
  await open();
  expect(document.querySelector(".who")).toBeNull();
});
