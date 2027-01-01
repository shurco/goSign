import { mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { setLocale } from "@/i18n/index.svelte";
import "@/ui/__tests__/setup";
import Exports from "../exports/+page.svelte";
import { settle } from "./answers";
import { button, changes, click, json, reads, reset, server, submit } from "./backend";

vi.mock("@/utils/auth", async (original) => ({
  ...(await original<object>()),
  fetchWithAuth: (await import("./backend")).fetchWithAuth
}));

const made = (id: string, state: string, more: object = {}) => ({
  id,
  state,
  from: "2026-01-01",
  to: "2026-12-31",
  states: ["completed"],
  done: 0,
  total: 1280,
  size: 2 * 1024 * 1024,
  expires_at: "2027-01-08T12:00:00Z",
  error: "",
  ...more
});

let page: ReturnType<typeof mount>;
let items: object[];

const shown = () => document.body.textContent ?? "";
const rows = () => [...document.querySelectorAll("li")];

async function open(list: object[] = []): Promise<void> {
  items = list;
  page = mount(Exports, { target: document.body });
  await settle();
}

beforeEach(() => {
  reset();
  setLocale("en");
  server.answer = ({ method, url }) => {
    if (method === "GET" && url === "/v1/exports") {
      return json({ data: { items, next_cursor: "" } });
    }
    return json({ data: { url: "/v1/files/f1?exp=1&sig=s" } });
  };
});

afterEach(() => {
  unmount(page);
  vi.restoreAllMocks();
  vi.useRealTimers();
});

it("shows what has become of every export", async () => {
  await open([
    made("e1", "ready"),
    made("e2", "expired"),
    made("e3", "failed", { error: "storage" }),
    made("e4", "failed", { error: "something new" })
  ]);

  expect(rows()).toHaveLength(4);
  expect(rows()[0].textContent).toContain("1,280 documents · 2 MB · download until");
  expect(rows()[0].textContent).toContain("Signed by all");
  expect(rows()[1].textContent).toContain("Expired on");
  expect(rows()[2].textContent).toContain("the file storage does not answer");
  expect(rows()[3].textContent).toContain("something went wrong");
  expect(button("Build archive").disabled).toBe(false);
});

it("asks how far a build is until it is done, and takes no second one meanwhile", async () => {
  vi.useFakeTimers();
  items = [made("e1", "running", { done: 412 })];
  page = mount(Exports, { target: document.body });
  await vi.advanceTimersByTimeAsync(0);

  expect(shown()).toContain("Documents collected: 412 of 1280");
  expect(button("Build archive").disabled).toBe(true);

  items = [made("e1", "ready")];
  await vi.advanceTimersByTimeAsync(3000);
  await vi.advanceTimersByTimeAsync(10_000);

  expect(shown()).toContain("download until");
  expect(button("Build archive").disabled).toBe(false);
  expect(reads).toHaveLength(2);
});

it("sends the dates and the states", async () => {
  await open();

  await submit();

  expect(changes).toEqual([{ method: "POST", url: "/v1/exports", body: { from: "", to: "", states: ["completed"] } }]);
});

it.each([
  ["export_in_progress", "One archive is built at a time"],
  ["export_limit", "Three archives are ready already"]
])("says why the server refuses with %s", async (code, text) => {
  vi.spyOn(console, "error").mockImplementation(() => {});
  await open();
  server.answer = ({ method }) =>
    method === "GET" ? json({ data: { items: [], next_cursor: "" } }) : json({ code }, 409);

  await submit();

  expect(document.querySelector('[role="alert"]')!.textContent).toContain(text);
});

it("puts what the server refuses under its field", async () => {
  await open();
  server.answer = () => json({ code: "fields_invalid", data: { fields: { states: "x" } } }, 422);

  await submit();

  expect(shown()).toContain("Choose at least one state of documents.");
});

it("takes the address from the server only when the download is asked for", async () => {
  const followed: string[] = [];
  vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(function (this: HTMLAnchorElement) {
    followed.push(this.getAttribute("href")!);
  });
  await open([made("e1", "ready")]);
  expect(reads).toEqual(["/v1/exports"]);

  await click("Download");

  expect(reads).toEqual(["/v1/exports", "/v1/exports/e1"]);
  expect(followed).toEqual(["/v1/files/f1?exp=1&sig=s"]);
});

it("builds an expired one again with the same filter", async () => {
  await open([made("e1", "expired")]);

  await click("Build again");

  expect(changes).toEqual([
    { method: "POST", url: "/v1/exports", body: { from: "2026-01-01", to: "2026-12-31", states: ["completed"] } }
  ]);
});

it("asks before it deletes", async () => {
  await open([made("e1", "ready")]);

  document.querySelector<HTMLButtonElement>('li [aria-label^="Delete:"]')!.click();
  await settle();
  expect(changes).toEqual([]);

  document
    .querySelector<HTMLFormElement>("dialog form")!
    .dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
  await settle();

  expect(changes).toEqual([{ method: "DELETE", url: "/v1/exports/e1", body: undefined }]);
});
