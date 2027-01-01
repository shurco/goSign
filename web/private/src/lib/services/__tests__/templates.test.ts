import { beforeEach, expect, it, vi } from "vitest";
import { loadFolders, loadTemplates } from "../templates";

const apiGet = vi.hoisted(() => vi.fn());
vi.mock("@/services/api", () => ({ apiGet }));

const FIRST = "/templates?sort_by=created_at&sort_order=asc&limit=100";

beforeEach(() => {
  apiGet.mockReset(); // a function that a hook returns is run after the test
});

it("reads the templates part after part, in the order of creation", async () => {
  const parts: Record<string, { items: { id: string }[]; next_cursor: string }> = {
    [FIRST]: { items: [{ id: "t1" }, { id: "t2" }], next_cursor: "a b" },
    [`${FIRST}&cursor=a+b`]: { items: [{ id: "t3" }], next_cursor: "" }
  };
  apiGet.mockImplementation(async (path: string) => ({ data: parts[path] }));

  expect((await loadTemplates()).map((template) => template.id)).toEqual(["t1", "t2", "t3"]);
  expect(apiGet.mock.calls.length).toBe(2);
});

it("reads the folders part after part, and puts them in the order of the language", async () => {
  apiGet.mockImplementation(async (path: string) => ({
    data: path.includes("cursor=")
      ? { items: [{ id: "f2", name: "Ежедневные" }], next_cursor: "" }
      : { items: [{ id: "f1", name: "Ёлки" }], next_cursor: "next" }
  }));

  expect((await loadFolders()).map((folder) => folder.id)).toEqual(["f2", "f1"]);
  expect(apiGet.mock.calls.map(([path]) => path)).toEqual(["/templates/folders", "/templates/folders?cursor=next"]);
});
