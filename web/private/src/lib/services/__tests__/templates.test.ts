import { beforeEach, expect, it, vi } from "vitest";
import { loadTemplates } from "../templates";

const apiGet = vi.hoisted(() => vi.fn());
vi.mock("@/services/api", () => ({ apiGet }));

let stored: string[];
let limit: number;
/** Changes the stored templates after the answer with this number, counted from 1. */
let afterAnswer: (request: number) => void;

beforeEach(() => {
  // The server cuts the limit and says so.
  limit = 100;
  afterAnswer = () => {};
  apiGet.mockReset().mockImplementation(async (path: string) => {
    const offset = Number(new URL(path, "http://localhost").searchParams.get("offset"));
    const items = stored.slice(offset, offset + limit).map((id) => ({ id }));
    const data = { items, total: stored.length, limit, offset };
    afterAnswer(apiGet.mock.calls.length);
    return { data };
  });
});

const names = (count: number) => Array.from({ length: count }, (_, i) => `t${i}`);
const remove = (id: string) => (stored = stored.filter((other) => other !== id));
const load = async () => (await loadTemplates()).map((template) => template.id);

it.each([0, 1, 99, 100, 199, 205])("loads %d templates", async (count) => {
  stored = names(count);

  expect(await load()).toEqual(stored);
  expect(apiGet.mock.calls.length).toBeLessThanOrEqual(3);
});

it("follows a server with a smaller limit", async () => {
  limit = 30;
  stored = names(70);

  expect(await load()).toEqual(stored);
});

// The rows after a deleted one move to the front, over the border of the pages.
it.each([
  ["a deletion", () => remove("t5")],
  ["the last known template deleted", () => remove("t99")],
  [
    "a deletion and an addition",
    () => {
      remove("t5");
      stored = [...stored, "new"];
    }
  ],
  ["many deletions", () => names(150).forEach(remove)]
])("shows every template after %s between two pages", async (_name, change) => {
  stored = names(205);
  afterAnswer = (request) => request === 1 && change();

  expect(await load()).toEqual(stored);
});

it("ends when the list never stops changing", async () => {
  stored = names(1000);
  afterAnswer = (request) => remove(`t${request}`);

  const loaded = await load();
  expect(new Set(loaded).size).toBe(loaded.length); // the same key twice breaks the page
  expect(loaded.length).toBeGreaterThan(900);
  expect(apiGet.mock.calls.length).toBeLessThan(50);
});

it("ends with a server that gives one template at a time", async () => {
  limit = 1;
  stored = names(3);

  expect(await load()).toEqual(stored);
  expect(apiGet.mock.calls.length).toBeLessThan(15);
});
