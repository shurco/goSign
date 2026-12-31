import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { setLocale } from "@/i18n/index.svelte";
import Portal from "../Portal.svelte";
import * as router from "./history.svelte";
import { field, form } from "./form";

vi.mock("$app/navigation", () => import("./history.svelte"));
vi.mock("$app/state", async () => ({ page: (await import("./history.svelte")).screen }));

const data = {
  state: "sent",
  title: "Agreement",
  sender: { organization: "Studio" },
  me: { state: "invited", role_id: "r1", name: "Mira", email: "mira@example.test" },
  form: form(field("city"), field("street"))
};

let component: ReturnType<typeof mount> | undefined;
const requests: string[] = [];

function answer(url: string, init?: RequestInit): Promise<Response> {
  requests.push(`${init?.method} ${url}`);
  return Promise.resolve(new Response(JSON.stringify({ success: true, data })));
}

const button = (text: string) =>
  [...document.querySelectorAll("button")].find((found) => found.textContent?.trim() === text)!;

/** A screen takes no taps in its first moments */
async function tap(text: string): Promise<void> {
  await vi.advanceTimersByTimeAsync(700);
  button(text).click();
  await vi.advanceTimersByTimeAsync(0);
  flushSync();
}

const type = (value: string) => {
  const input = document.querySelector("input")!;
  input.value = value;
  input.dispatchEvent(new Event("input", { bubbles: true }));
  flushSync();
};

beforeEach(() => {
  vi.useFakeTimers();
  router.reset();
  requests.length = 0;
  vi.stubGlobal("fetch", vi.fn(answer));
  vi.spyOn(history, "back").mockImplementation(() => router.back());
  vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
    throw new DOMException("blocked", "SecurityError");
  });
  vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
    throw new DOMException("blocked", "SecurityError");
  });
});

afterEach(() => {
  if (component) {
    unmount(component);
    component = undefined;
  }
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  vi.useRealTimers();
  setLocale("en");
});

async function open(): Promise<void> {
  component = mount(Portal, { target: document.body, props: { token: "secret" } });
  await vi.advanceTimersByTimeAsync(0);
  flushSync();
}

it("keeps every answer on the way back and forth, with a storage that throws", async () => {
  await open();
  expect(requests).not.toContain("POST /v1/sign/secret/open");
  await tap("Start");
  expect(requests).toContain("POST /v1/sign/secret/open");
  type("Berlin");
  await tap("Next");
  type("Main");
  await tap("Back");
  expect(document.querySelector("input")!.value).toBe("Berlin");
  await tap("Next");
  expect(document.querySelector("input")!.value).toBe("Main");
  expect(requests).toContain("PUT /v1/sign/secret/draft");
});

it("says when to try the download of the draft again", async () => {
  const page = { id: "p1", width: 600, height: 800, preview_url: "/v1/files/p1" };
  vi.stubGlobal("fetch", (url: string) => {
    const limited = url.endsWith("/document");
    const body = limited ? { code: "rate_limited" } : { data: { ...data, pages: [page] } };
    const headers: Record<string, string> = limited ? { "Retry-After": "120" } : {};
    return Promise.resolve(new Response(JSON.stringify(body), { status: limited ? 429 : 200, headers }));
  });
  await open();
  await tap("Read the whole document");
  await tap("Download the draft");
  expect(document.body.textContent).toContain("Try again in 2 min");
});
