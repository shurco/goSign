import { flushSync } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { setLocale } from "@/i18n/index.svelte";
import * as router from "./history.svelte";
import { field, form } from "./form";
import { button, close, open, tap, type } from "./page";

vi.mock("$app/navigation", () => import("./history.svelte"));
vi.mock("$app/state", async () => ({ page: (await import("./history.svelte")).screen }));

const data = {
  state: "sent",
  title: "Agreement",
  sender: { organization: "Studio" },
  me: { state: "invited", role_id: "r1", name: "Mira", email: "mira@example.test" },
  form: form(field("city"), field("street"))
};

const requests: string[] = [];

function answer(url: string, init?: RequestInit): Promise<Response> {
  requests.push(`${init?.method} ${url}`);
  return Promise.resolve(new Response(JSON.stringify({ success: true, data })));
}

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
  close();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  vi.useRealTimers();
  setLocale("en");
});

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

const consent = { version: "v1", texts: { en: "I agree" } };

/** A document with one optional question, so that the review is two taps away */
function serve(complete: () => Promise<Response>): () => number {
  let sent = 0;
  const asked = field("city", "text", { required: false });
  vi.stubGlobal("fetch", (url: string) => {
    if (url.endsWith("/complete")) {
      sent++;
      return complete();
    }
    const body = { data: { ...data, form: form(asked), consent } };
    return Promise.resolve(new Response(JSON.stringify(body)));
  });
  return () => sent;
}

const signed = () => {
  const receipt = { signed_at: "2026-01-01T10:00:00Z", signature_ids: [], next_signer: "", completed: false };
  return Promise.resolve(new Response(JSON.stringify({ data: receipt })));
};

async function toReview(): Promise<void> {
  await open();
  await tap("Start");
  await tap("Skip");
}

const tick = () => {
  document.querySelector<HTMLInputElement>('input[type="checkbox"]')!.click();
  flushSync();
};

it("does not sign with a double tap or without consent", async () => {
  const sent = serve(signed);
  await open();
  await tap("Start");
  await tap("Next");
  await vi.advanceTimersByTimeAsync(300);
  tick();
  button("Sign the document").click();
  expect(sent()).toBe(0);
  tick();
  await tap("Sign the document");
  expect(sent()).toBe(0);
});

it("finishes on a second try after a lost answer", async () => {
  let lost = true;
  const sent = serve(() => (lost ? Promise.reject(new TypeError("offline")) : signed()));
  await toReview();
  tick();
  await tap("Sign the document");
  expect(document.body.textContent).not.toContain("Signed!");
  lost = false;
  await tap("Sign the document");
  expect(sent()).toBe(2);
  expect(document.body.textContent).toContain("Signed!");
});

it("does not decline at the first tap", async () => {
  serve(signed);
  const calls = vi.spyOn(globalThis, "fetch");
  await open();
  await tap("Menu");
  await tap("Decline to sign");
  expect(calls.mock.calls.filter(([url]) => String(url).endsWith("/decline"))).toHaveLength(0);
});

it("says above the button that all pictures together are too large", async () => {
  const fields = { city: "The images have too many pixels together" };
  serve(() =>
    Promise.resolve(new Response(JSON.stringify({ code: "fields_invalid", data: { fields } }), { status: 422 }))
  );
  await toReview();
  tick();
  await tap("Sign the document");
  expect(document.body.textContent).toContain("All pictures together are too large");
  expect(document.body.textContent).toContain("All correct?");
});

it.each([
  [true, "We will email a link to the finished PDF to mira@example.test."],
  [false, "Keep this link"]
])("promises an email only where the server sends it: %s", async (mailed, words) => {
  const receipt = { signed_at: "2026-01-01T10:00:00Z", signature_ids: [], next_signer: "", completed: false, mailed };
  serve(() => Promise.resolve(new Response(JSON.stringify({ data: receipt }))));
  await toReview();
  tick();
  await tap("Sign the document");
  expect(document.body.textContent).toContain(words);
});

it("offers no draft of a document that is signed", async () => {
  const pages = [{ id: "p1", width: 600, height: 800, preview_url: "/v1/files/p1" }];
  const signedByMe = { ...data, me: { ...data.me, state: "signed" }, pages };
  vi.stubGlobal("fetch", () => Promise.resolve(new Response(JSON.stringify({ data: signedByMe }))));
  await open();
  await tap("Menu");
  expect(document.body.textContent).toContain("Language");
  expect(button("Read the whole document")).toBeUndefined();
  expect(button("Download the draft")).toBeUndefined();
});

it("opens the check of the document outside the frame of another site", async () => {
  const signed = { ...data, state: "completed", me: { ...data.me, state: "signed" } };
  vi.stubGlobal("fetch", () => Promise.resolve(new Response(JSON.stringify({ data: signed }))));
  vi.stubGlobal("parent", {});
  await open();
  expect(document.querySelector('a[href="/verify"]')!.getAttribute("target")).toBe("_blank");
});
