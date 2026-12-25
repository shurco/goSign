import { beforeEach, expect, it, vi } from "vitest";
import { loadTemplates } from "../templates";

const apiGet = vi.hoisted(() => vi.fn());
vi.mock("@/services/api", () => ({ apiGet }));

let stored: { id: string }[];
let limit: number;

beforeEach(() => {
  // The server cuts the limit and says so.
  limit = 100;
  apiGet.mockReset().mockImplementation(async (path: string) => {
    const offset = Number(new URL(path, "http://localhost").searchParams.get("offset"));
    return { data: { items: stored.slice(offset, offset + limit), total: stored.length, limit, offset } };
  });
});

const templates = (count: number) => Array.from({ length: count }, (_, i) => ({ id: `t${i}` }));

it.each([
  [0, 1],
  [100, 1],
  [250, 3]
])("loads %d templates with %d requests", async (count, requests) => {
  stored = templates(count);

  expect(await loadTemplates()).toEqual(stored);
  expect(apiGet).toHaveBeenCalledTimes(requests);
});

it("follows a server with a smaller limit", async () => {
  limit = 30;
  stored = templates(70);

  expect(await loadTemplates()).toEqual(stored);
});

// A list with the same key twice breaks the page.
it("takes a template that has moved to the next page once", async () => {
  limit = 1;
  const answers = [["a"], ["a"], ["b"]];
  apiGet.mockImplementation(async () => ({
    data: { items: answers.shift()!.map((id) => ({ id })), total: 3, limit }
  }));

  expect(await loadTemplates()).toEqual([{ id: "a" }, { id: "b" }]);
});
