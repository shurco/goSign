import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ApiError } from "@/services/api";
import TemplateLibrary from "../TemplateLibrary.svelte";

interface Stored {
  id: string;
  name: string;
  folder_id: string;
}

let templates: Stored[];
let folders: { id: string; name: string }[];
let answer: <T>(data: T) => Promise<T>;
let refuseDelete: boolean;
const post = vi.fn();

vi.mock("$app/state", () => ({ page: { params: {}, url: new URL("http://localhost/templates") } }));
vi.mock("$app/navigation", () => ({ goto: () => {} }));
vi.mock("@/services/api", async (importOriginal) => ({
  ...(await importOriginal<object>()),
  // The answer has the data of the moment of the request, also when it comes late.
  apiGet: (path: string) => {
    if (path === "/templates/folders") {
      return answer({ data: [...folders] });
    }
    const offset = Number(new URL(path, "http://localhost").searchParams.get("offset"));
    return answer({ data: { items: templates.slice(offset, offset + 100), total: templates.length, limit: 100 } });
  },
  apiDelete: async (path: string) => {
    if (refuseDelete) {
      throw new Error("Template not found");
    }
    const id = path.split("/").pop();
    folders = folders.filter((folder) => folder.id !== id);
    templates = templates.filter((template) => template.id !== id);
    return { data: { id } };
  },
  apiPost: (path: string, body: { name: string }) => post(path, body),
  apiPut: async () => ({})
}));

let library: Record<string, never>;

const settle = async (): Promise<void> => {
  await new Promise((resolve) => setTimeout(resolve));
  flushSync();
};

const lease = (i: number): Stored => ({ id: `t${i}`, name: `Lease ${String(i).padStart(3, "0")}`, folder_id: "" });

const text = () => document.body.textContent;

function click(find: (button: HTMLButtonElement) => boolean): void {
  [...document.querySelectorAll("button")].find(find)!.click();
  flushSync();
}

const byTitle = (title: string) => click((button) => button.title === title);

const goToPage = (page: string) => click((button) => button.textContent?.trim() === page);

function type(value: string): void {
  const search = document.querySelector<HTMLInputElement>(".search-input")!;
  search.value = value;
  search.dispatchEvent(new Event("input", { bubbles: true }));
  flushSync();
}

async function open(): Promise<void> {
  library = mount(TemplateLibrary, { target: document.body });
  await settle();
}

beforeEach(() => {
  templates = [];
  folders = [];
  answer = async (data) => data;
  refuseDelete = false;
  post.mockReset();
  vi.stubGlobal("confirm", () => true);
  vi.stubGlobal("alert", vi.fn());
});

afterEach(() => {
  unmount(library);
  vi.unstubAllGlobals();
});

it("shows and finds templates after the first hundred", async () => {
  templates = Array.from({ length: 205 }, (_, i) => lease(i));
  await open();

  expect(text()).toContain("of 205 entries");
  type("204");
  expect(text()).toContain("Lease 204");
});

it("tells that the library did not load, and keeps what it has shown", async () => {
  vi.spyOn(console, "error").mockImplementation(() => {});
  const error = () => document.querySelector('[role="alert"]')?.textContent;
  templates = [lease(1)];
  answer = () => Promise.reject(new ApiError(403, "You do not have permission to do this.", "forbidden"));
  await open();
  expect(error()).toContain("You do not have permission to do this.");
  expect(text()).not.toContain("No items found");
  unmount(library);

  answer = async (data) => data;
  await open();
  expect(error()).toBeUndefined();
  answer = () => Promise.reject(new Error("no network"));
  post.mockResolvedValue({});
  byTitle("Copy template");
  await settle();
  expect(error()).toContain("Failed to load the data.");
  expect(text()).toContain("Lease 001");
});

it("goes back to a page that exists when a filter leaves fewer rows", async () => {
  templates = Array.from({ length: 30 }, (_, i) => lease(i));
  await open();
  goToPage("3");
  expect(text()).toContain("Lease 029");

  type("001");
  expect(text()).toContain("Lease 001");
});

it("does not show a deleted folder when an older load is still running", async () => {
  folders = [
    { id: "f1", name: "Contracts" },
    { id: "f2", name: "Offers" }
  ];
  await open();

  const answers: (() => void)[] = [];
  answer = (data) => new Promise((resolve) => answers.push(() => resolve(data)));
  for (let i = 0; i < 2; i++) {
    document.querySelectorAll<HTMLButtonElement>('button[title="Delete"]')[i].click();
    await settle();
  }
  // The answers to the first deletion, which still have the second folder, come last.
  answers.reverse().forEach((send) => send());
  await settle();

  expect(text()).not.toContain("Contracts");
  expect(text()).not.toContain("Offers");
});

it("copies a template once and shows the copy", async () => {
  templates = [lease(1)];
  await open();
  let finish = (): void => {};
  post.mockImplementation((_path, { name }) => {
    templates = [...templates, { id: "c1", name, folder_id: "" }];
    return new Promise((resolve) => (finish = () => resolve({ data: { id: "c1" } })));
  });

  byTitle("Copy template");
  byTitle("Copy template"); // a double click
  finish();
  await settle();

  expect(post).toHaveBeenCalledExactlyOnceWith("/templates/t1/copy", { name: "Lease 001 (copy)" });
  expect(text()).toContain("Lease 001 (copy)");
});

it("cuts a long name, so that the name of the copy fits", async () => {
  templates = [{ id: "t1", name: "🖋".repeat(255), folder_id: "" }];
  await open();
  post.mockResolvedValue({ data: {} });

  byTitle("Copy template");
  await settle();

  const name = post.mock.calls[0][1].name as string;
  expect([...name].length).toBeLessThanOrEqual(255);
  expect(name).toMatch(/^(🖋)+ \(copy\)$/u);
});

it("tells that a template was not copied and lets try again", async () => {
  vi.spyOn(console, "error").mockImplementation(() => {});
  templates = [lease(1)];
  await open();
  post.mockRejectedValue(new Error("Failed to copy template"));

  for (let i = 1; i < 3; i++) {
    byTitle("Copy template");
    await settle();
    expect(alert).toHaveBeenCalledTimes(i);
  }
  expect(alert).toHaveBeenLastCalledWith("Failed to copy the template. Please try again.");
});

it("deletes a template only after a confirmation", async () => {
  templates = [lease(1), lease(2)];
  await open();
  const confirm = vi.fn(() => false);
  vi.stubGlobal("confirm", confirm);

  byTitle("Delete Template");
  await settle();
  expect(confirm).toHaveBeenCalledExactlyOnceWith(
    'Delete the template "Lease 001"? Documents that were made from it will still open.'
  );
  expect(text()).toContain("Lease 001");

  confirm.mockReturnValue(true);
  byTitle("Delete Template");
  await settle();
  expect(text()).not.toContain("Lease 001");
  expect(text()).toContain("Lease 002");
});

it("tells that a template was not deleted and shows what the server has", async () => {
  vi.spyOn(console, "error").mockImplementation(() => {});
  templates = [lease(1)];
  await open();
  refuseDelete = true;
  templates = []; // somebody else has deleted it

  byTitle("Delete Template");
  await settle();

  expect(alert).toHaveBeenCalledExactlyOnceWith("Failed to delete the template. Please try again.");
  expect(text()).not.toContain("Lease 001");
});
