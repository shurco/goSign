import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import TemplateLibrary from "../TemplateLibrary.svelte";

interface Stored {
  id: string;
  name: string;
  folder_id: string;
}

let templates: Stored[];
let folders: { id: string; name: string }[];
let answer: <T>(data: T) => Promise<T>;

vi.mock("$app/state", () => ({ page: { params: {}, url: new URL("http://localhost/templates") } }));
vi.mock("$app/navigation", () => ({ goto: () => {} }));
vi.mock("@/services/api", () => ({
  // The answer has the data of the moment of the request, also when it comes late.
  apiGet: (path: string) => {
    if (path === "/templates/folders") {
      return answer({ data: [...folders] });
    }
    const offset = Number(new URL(path, "http://localhost").searchParams.get("offset"));
    return answer({ data: { items: templates.slice(offset, offset + 100), total: templates.length, limit: 100 } });
  },
  apiDelete: async (path: string) => {
    const id = path.split("/").pop();
    folders = folders.filter((folder) => folder.id !== id);
    templates = templates.filter((template) => template.id !== id);
    return { data: { id } };
  },
  apiPost: async () => ({}),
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
