import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import type { DocumentItem, DocumentList } from "@/components/documents/documents";
import { useCurrentUser } from "@/composables/useCurrentUser.svelte";
import { setLocale } from "@/i18n/index.svelte";
import { dismiss, flush, undo } from "@/ui/toast.svelte";
import Page from "../+page.svelte";
import { permissionsOf } from "@/utils/__tests__/permissions";

const address = vi.hoisted(() => ({ url: new URL("http://localhost/documents") }));
const goto = vi.hoisted(() => vi.fn());
const apiGet = vi.hoisted(() => vi.fn());
const apiPost = vi.hoisted(() => vi.fn());

vi.mock("$app/state", () => ({ page: address }));
vi.mock("$app/navigation", () => ({ goto }));
vi.mock("@/services/api", async (original) => ({
  ...(await original<typeof import("@/services/api")>()),
  apiGet,
  apiPost
}));

let shown: ReturnType<typeof mount> | undefined;

const item = (id: string, over: Partial<DocumentItem> = {}): DocumentItem => ({
  id,
  title: `Title ${id}`,
  status: "sent",
  expires_at: null,
  created_at: "2026-12-20T10:00:00Z",
  last_event: { type: "signer.opened", at: new Date().toISOString() },
  signers: [{ id: `s-${id}`, name: "Ann", state: "opened", is_me: false }],
  ...over
});

const list = (items: DocumentItem[]): { data: DocumentList } => ({
  data: { items, counts: { mine: 0, others: items.length, draft: 0, archive: 0 }, next_cursor: "" }
});

/** Answers every question of the list with what `answer` gives for its address. */
function serve(answer: (path: string) => { data: DocumentList } | Promise<{ data: DocumentList }>): void {
  apiGet.mockImplementation(async (path: string) =>
    path === "/users/me"
      ? { data: { user: {}, organization: { role: "member" }, permissions: permissionsOf("member") } }
      : answer(path)
  );
}

async function settle(): Promise<void> {
  await vi.advanceTimersByTimeAsync(0);
  flushSync();
}

async function open(path = "/documents"): Promise<void> {
  address.url = new URL(path, "http://localhost");
  await useCurrentUser().loadUserData();
  shown = mount(Page, { target: document.body });
  await settle();
}

const titles = () => [...document.querySelectorAll("li h2")].map((title) => title.textContent?.trim());
const button = (text: string) =>
  [...document.querySelectorAll("button")].find((found) => found.textContent?.trim() === text)!;

async function type(text: string): Promise<void> {
  const input = document.querySelector<HTMLInputElement>('input[type="search"]')!;
  input.value = text;
  input.dispatchEvent(new Event("input", { bubbles: true }));
  await vi.advanceTimersByTimeAsync(300);
  flushSync();
}

beforeEach(() => {
  vi.useFakeTimers();
  vi.clearAllMocks();
  setLocale("en");
});

afterEach(async () => {
  await flush();
  dismiss();
  if (shown) {
    unmount(shown);
  }
  shown = undefined;
  document.body.innerHTML = "";
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

it("does not let the answer to an older search replace the newer one", async () => {
  const answers = new Map<string, (value: { data: DocumentList }) => void>();
  serve((path) => {
    if (!path.includes("q=")) {
      return list([item("start")]);
    }
    return new Promise((resolve) => answers.set(path.split("q=")[1], resolve));
  });
  await open();

  await type("le");
  await type("lease");
  answers.get("lease")!(list([item("new")]));
  await settle();
  answers.get("le")!(list([item("old")]));
  await settle();

  expect(titles()).toEqual(["Title new"]);
});

it("asks for the group of the address and puts a chosen one there", async () => {
  serve(() => list([item("a")]));
  await open("/documents?group=draft");

  expect(apiGet).toHaveBeenCalledWith("/documents?group=draft");
  const radio = document.querySelector<HTMLInputElement>('input[type="radio"][value="archive"]')!;
  radio.click();

  expect(goto).toHaveBeenCalledExactlyOnceWith("/documents?group=archive", expect.anything());
});

it("puts the document that waits for the user with the nearest deadline at the top", async () => {
  const mine = (id: string, expires: string) =>
    item(id, { expires_at: expires, signers: [{ id: "me", name: "", state: "invited", is_me: true }] });
  const both = [mine("later", "2027-02-01T00:00:00Z"), mine("sooner", "2027-01-01T00:00:00Z")];
  serve(() => list(both));
  await open();

  expect(document.querySelector("h2")?.textContent?.trim()).toBe("Title sooner");
  expect(button("Your signature")).toBeDefined();
  expect(titles()).toEqual(["Title later"]);
});

it("sends a reminder 8 seconds after a press, with the button switched off at once", async () => {
  serve(() => list([item("a")]));
  apiPost.mockResolvedValue({ data: {} });
  await open();

  button("Remind").click();
  await settle();

  expect(button("Reminded").disabled).toBe(true);
  expect(apiPost).not.toHaveBeenCalled();
  await vi.advanceTimersByTimeAsync(8000);
  expect(apiPost).toHaveBeenCalledExactlyOnceWith("/documents/a/remind", undefined, { keepalive: true });
});

/** A finger that pulls the first row to the right, past the threshold of a row without a layout */
async function swipe(): Promise<void> {
  const row = document.querySelector("li")!;
  for (const [type, clientX] of [
    ["pointerdown", 100],
    ["pointermove", 300],
    ["pointerup", 300]
  ] as const) {
    row.dispatchEvent(new PointerEvent(type, { bubbles: true, pointerType: "touch", isPrimary: true, clientX }));
  }
  await settle();
}

it("reminds by a swipe, and takes it back before anything is sent", async () => {
  serve(() => list([item("a")]));
  await open();

  await swipe();
  expect(button("Reminded").disabled).toBe(true);
  undo();
  await vi.advanceTimersByTimeAsync(8000);
  flushSync();

  expect(apiPost).not.toHaveBeenCalled();
  expect(button("Remind").disabled).toBe(false);
});

it("only opens the send page by a swipe along a draft, and sends nothing", async () => {
  serve(() => list([item("a", { status: "draft" })]));
  await open();

  await swipe();

  expect(goto).toHaveBeenCalledExactlyOnceWith("/documents/new?draft=a");
  expect(apiPost).not.toHaveBeenCalled();
});

it("opens the document by a swipe when it waits for the user, and signs nothing", async () => {
  const assign = vi.fn();
  vi.stubGlobal("location", { ...window.location, assign });
  const me = (id: string) => ({ id, name: "", state: "invited" as const, is_me: true });
  const both = [
    item("top", { expires_at: "2027-01-01T00:00:00Z", signers: [me("s1")] }),
    item("row", { expires_at: "2027-02-01T00:00:00Z", signers: [me("s2")] })
  ];
  serve(() => list(both));
  apiPost.mockResolvedValue({ data: { link: "/s/abc" } });
  await open();

  await swipe();

  expect(apiPost).toHaveBeenCalledExactlyOnceWith("/documents/row/signers/s2/link");
  expect(assign).toHaveBeenCalledExactlyOnceWith("/s/abc");
});

it("leads to the send page from a draft and from a closed document", async () => {
  serve(() => list([item("a", { status: "declined" }), item("b", { status: "draft" })]));
  await open();

  expect(document.querySelector('a[href="/documents/new?from=a"]')?.textContent?.trim()).toBe("Repeat");
  expect(document.querySelector('a[href="/documents/new?draft=b"]')?.textContent?.trim()).toBe("Finish");
});

it("names in a row whose turn it is, and nobody who has signed or waits", async () => {
  const signer = (name: string, state: "signed" | "opened" | "waiting") => ({ id: name, name, state, is_me: false });
  const signers = [signer("Ann", "signed"), signer("Bob", "opened"), signer("Eve", "waiting")];
  const long = new Date(Date.now() - 9 * 86_400_000).toISOString();
  // The first unopened document goes to the yellow band, the second stays a row
  const unopened = (id: string) =>
    item(id, { signers: [{ ...signers[1], state: "invited" }], last_event: { type: "signer.invited", at: long } });
  serve(() => list([item("a", { signers }), unopened("b"), unopened("c")]));
  await open();

  const words = [...document.querySelectorAll("li p strong")].map((found) => found.textContent);
  expect(words).toEqual(["Waiting for Bob", "Not opened for 9 days: Bob"]);
});

it("links to the numbers and events", async () => {
  serve(() => list([item("a")]));
  await open();

  expect(document.querySelector('a[href="/documents/activity"]')).not.toBeNull();
});

it("starts an empty cabinet with a PDF or the sample, without zeros or filters", async () => {
  serve(() => list([]));
  await open();

  expect(document.querySelector('input[type="file"]')).not.toBeNull();
  expect(button("Try the sample")).toBeDefined();
  expect(document.querySelector('input[type="radio"]')).toBeNull();
  expect(document.querySelectorAll("h1")).toHaveLength(1);
});

it("searches and orders in one line, named for a screen reader and without labels on the screen", async () => {
  serve(() => list([item("b"), item("a")]));
  await open();

  const search = document.querySelector<HTMLInputElement>('input[type="search"][aria-label="Document or person"]')!;
  const order = document.querySelector<HTMLSelectElement>('select[aria-label="Order"]')!;
  expect(search.parentElement).toBe(order.parentElement);
  expect(document.querySelector("label[for]")).toBeNull();

  order.value = "title";
  order.dispatchEvent(new Event("change", { bubbles: true }));
  flushSync();

  expect(titles()).toEqual(["Title a", "Title b"]);
});

it("names in the yellow band those who have not opened the document, and nobody else", async () => {
  const signer = (name: string, state: "opened" | "invited") => ({ id: name, name, state, is_me: false });
  const last_event = { type: "signer.invited", at: new Date(Date.now() - 9 * 86_400_000).toISOString() };
  const signers = [signer("Ann", "opened"), signer("Bob", "invited"), signer("Eve", "invited")];
  serve(() => list([item("a", { last_event, signers })]));
  await open();

  expect(document.querySelector('[data-tone="yellow"] p')?.textContent).toBe("Not opened for 9 days: Bob, Eve");
});
