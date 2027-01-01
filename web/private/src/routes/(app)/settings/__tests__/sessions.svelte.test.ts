import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import type { Session } from "@/models";
import { ApiError } from "@/services/api";
import Sessions from "../security/Sessions.svelte";
import { settle } from "./answers";

const session = (id: string, extra: Partial<Session> = {}): Session => ({
  id,
  user_agent: "Mozilla/5.0 (Windows NT 10.0; rv:143.0) Gecko/20100101 Firefox/143.0",
  ip: "203.0.113.7",
  method: "password",
  created_at: "2026-12-01T10:00:00Z",
  last_seen_at: "2026-12-29T09:02:00Z",
  expires_at: "2027-01-05T09:02:00Z",
  current: false,
  ...extra
});

let items: Session[] = [];
const apiGet = vi.fn(async () => ({ data: { items, next_cursor: "" } }));
const apiDelete = vi.fn(async (_path: string): Promise<unknown> => ({}));
let page: ReturnType<typeof mount>;

vi.mock("@/services/api", async (original) => ({
  ...(await original<object>()),
  apiGet: () => apiGet(),
  apiDelete: (path: string) => apiDelete(path)
}));

const rows = () => [...document.querySelectorAll("li")].map((row) => row.textContent!.replace(/\s+/g, " ").trim());
const button = (text: string) =>
  [...document.querySelectorAll("section button")].find((candidate) => candidate.textContent?.trim() === text);

const press = (text: string) => (button(text) as HTMLButtonElement).click();

async function open(shown: Session[]): Promise<void> {
  items = shown;
  page = mount(Sessions, { target: document.body });
  await settle();
}

beforeEach(() => {
  apiGet.mockClear();
  apiDelete.mockReset();
});

afterEach(() => {
  unmount(page);
  document.body.innerHTML = "";
});

it("shows the browser, the city, the address and the time, and marks this session", async () => {
  await open([session("a", { current: true, city: "Berlin" }), session("b")]);

  expect(rows()[0]).toContain("Firefox, Windows");
  expect(rows()[0]).toContain("Berlin · IP 203.0.113.7 · Now");
  expect(rows()[0]).toContain("This session");
  expect(rows()[1]).toContain("IP 203.0.113.7 · ");
  expect(rows()[1]).not.toMatch(/Berlin|Now|This session/);
});

it("closes one session and loads the list again", async () => {
  await open([session("a", { current: true }), session("b")]);
  items = items.slice(0, 1);

  press("Close");
  await settle();

  expect(apiDelete).toHaveBeenCalledExactlyOnceWith("/users/me/sessions/b");
  expect(rows()).toHaveLength(1);
  expect(button("Close the others")).toBeUndefined();
});

it("takes a session that has ended by itself as closed", async () => {
  apiDelete.mockRejectedValueOnce(new ApiError(404, "gone", "not_found"));
  await open([session("a", { current: true }), session("b")]);

  press("Close");
  await settle();

  expect(apiGet).toHaveBeenCalledTimes(2);
});

it("closes the others only after the question is answered", async () => {
  await open([session("a", { current: true }), session("b")]);

  press("Close the others");
  flushSync();
  expect(apiDelete).not.toHaveBeenCalled();

  document.querySelector("dialog form")!.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
  await settle();

  expect(apiDelete).toHaveBeenCalledExactlyOnceWith("/users/me/sessions");
});
