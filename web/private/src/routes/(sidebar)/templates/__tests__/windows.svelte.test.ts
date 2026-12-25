import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import TemplateLibrary from "../TemplateLibrary.svelte";

// jsdom has no Web Animations API, which the modal transition uses
Element.prototype.animate = () => ({ cancel: () => {} }) as unknown as Animation;

vi.mock("$app/state", () => ({ page: { params: {}, url: new URL("http://localhost/templates") } }));
vi.mock("$app/navigation", () => ({ goto: () => {} }));

const save = vi.hoisted(() => vi.fn());
vi.mock("@/services/api", () => ({
  apiGet: async (path: string) =>
    path === "/templates/folders"
      ? { data: [{ id: "f1", name: "Contracts" }] }
      : { data: { templates: [{ id: "t1", name: "Lease", folder_id: "" }] } },
  apiDelete: save,
  apiPost: save,
  apiPut: save
}));

let library: Record<string, never>;

const settle = async (): Promise<void> => {
  await new Promise((resolve) => setTimeout(resolve));
  flushSync();
};

beforeEach(async () => {
  save.mockReset().mockResolvedValue({ data: {} });
  vi.stubGlobal("alert", vi.fn());
  library = mount(TemplateLibrary, { target: document.body });
  await settle();
});

afterEach(() => {
  unmount(library);
  document.body.innerHTML = "";
  vi.unstubAllGlobals();
});

const button = (find: (b: HTMLButtonElement) => boolean): HTMLButtonElement =>
  [...document.querySelectorAll("button")].findLast(find)!;
const byText = (text: string) => button((b) => b.textContent?.trim() === text);
const byTitle = (title: string) => button((b) => b.title === title);

async function submit(open: () => HTMLButtonElement, label: string, input?: string): Promise<void> {
  open().click();
  flushSync();
  await settle();
  if (input) {
    const field = document.querySelector<HTMLInputElement>(input)!;
    field.value = "Rent";
    field.dispatchEvent(new Event("input", { bubbles: true }));
    flushSync();
  }
  byText(label).click();
  await settle();
}

// A window that stays in the state "sending" can be used only once until the page is loaded again.
it.each([
  ["creates a folder", () => byText("New Folder"), "Create", "#createFolderName"],
  ["renames a folder", () => byTitle("Rename Folder"), "Save", "#renameFolderName"],
  ["edits a template", () => byTitle("Edit template"), "Save", "#editTemplateName"],
  ["moves a template", () => byTitle("Move to folder"), "Move", undefined]
] as const)("%s twice, also after an error", async (_name, open, label, input) => {
  vi.spyOn(console, "error").mockImplementation(() => {});
  save.mockRejectedValueOnce(new Error("The server is busy"));

  await submit(open, label, input);
  expect(save).toHaveBeenCalledOnce();
  expect(alert).toHaveBeenCalledOnce();

  byText(label).click();
  await settle();
  expect(save).toHaveBeenCalledTimes(2);

  await submit(open, label, input);
  expect(save).toHaveBeenCalledTimes(3);
});
