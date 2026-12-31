import { flushSync } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { setLocale } from "@/i18n/index.svelte";
import { field, form } from "./form";
import * as router from "./history.svelte";
import { click, close, heading, open, tap, type } from "./page";

vi.mock("$app/navigation", () => import("./history.svelte"));
vi.mock("$app/state", async () => ({ page: (await import("./history.svelte")).screen }));

const at = (y: number) => ({ places: [{ page_id: "p1", x: 0.1, y, w: 0.2, h: 0.05 }] });
const data = {
  state: "sent",
  title: "Agreement",
  sender: { organization: "Studio" },
  me: { state: "invited", role_id: "r1", name: "Mira", email: "mira@example.test" },
  form: form(
    field("city", "text", { required: false, ...at(0.1) }),
    field("street", "text", { required: false, ...at(0.2) }),
    field("fixed", "text", { read_only: true, default: "as is", ...at(0.3) }),
    field("theirs", "text", { role_id: "r2", ...at(0.4) }),
    field("signed", "date", { default: "{{date}}", ...at(0.5) })
  ),
  pages: [{ id: "p1", width: 600, height: 800, preview_url: "/v1/files/p1" }]
};

/** The place of a field in the pane beside the question */
const place = (name: string) => document.querySelector<HTMLButtonElement>(`aside button.mark[aria-label="${name}"]`);

beforeEach(() => {
  vi.useFakeTimers();
  setLocale("en");
  router.reset();
  vi.stubGlobal("fetch", () => Promise.resolve(new Response(JSON.stringify({ data }))));
  vi.spyOn(history, "back").mockImplementation(() => router.back());
  vi.spyOn(history, "go").mockImplementation((delta) => router.go(delta!));
});

afterEach(() => {
  close();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

it("frames only the own open fields, also without an answer", async () => {
  await open();
  expect(place("city")!.textContent!.trim()).toBe("city");
  expect(place("street")).not.toBeNull();
  for (const name of ["fixed", "theirs", "signed"]) {
    expect(place(name)).toBeNull();
  }
});

it("starts the signing and opens the question of the tapped place", async () => {
  await open();
  await click(place("street")!);
  expect(heading()).toBe("street");
  type("Main");
  await click(place("city")!);
  expect(heading()).toBe("city");
  await click(place("street")!);
  expect(document.querySelector("input")!.value).toBe("Main");
});

it("goes back to the review after a tap there, also over several places", async () => {
  await open();
  await tap("Start");
  await tap("Skip");
  await tap("Skip");
  expect(heading()).toBe("All correct?");
  await click(place("city")!);
  await click(place("street")!);
  await tap("Next");
  flushSync();
  expect(heading()).toBe("All correct?");
});
