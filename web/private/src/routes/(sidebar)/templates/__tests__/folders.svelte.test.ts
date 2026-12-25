import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import TemplateLibrary from "../TemplateLibrary.svelte";

let folderDeleted: boolean;
let answerDelete: () => Promise<object>;

const location = vi.hoisted(() => ({ params: {} as { id?: string }, url: new URL("http://localhost/templates") }));
vi.mock("$app/state", () => ({ page: location }));
vi.mock("$app/navigation", () => ({ goto: () => {} }));
vi.mock("@/services/api", () => ({
  // The server moves the templates of a deleted folder to the root.
  apiGet: async (path: string) =>
    path === "/templates/folders"
      ? { data: folderDeleted ? [] : [{ id: "f1", name: "Contracts" }] }
      : { data: { items: [{ id: "t1", name: "Lease", folder_id: folderDeleted ? "" : "f1" }], total: 1, limit: 100 } },
  apiDelete: () => answerDelete(),
  apiPost: async () => ({}),
  apiPut: async () => ({})
}));

let library: Record<string, never>;

const settle = async (): Promise<void> => {
  await new Promise((resolve) => setTimeout(resolve));
  flushSync();
};

beforeEach(async () => {
  folderDeleted = false;
  vi.stubGlobal("confirm", () => true);
  vi.stubGlobal("alert", vi.fn());
  library = mount(TemplateLibrary, { target: document.body });
  await settle();
  expect(document.body.textContent).toContain("Contracts");
  expect(document.body.textContent).not.toContain("Lease");
});

afterEach(() => {
  unmount(library);
  vi.unstubAllGlobals();
});

function clickDelete(): void {
  document.querySelector<HTMLButtonElement>('button[title="Delete"]')?.click();
}

it("shows the templates of a deleted folder in the root", async () => {
  answerDelete = async () => {
    folderDeleted = true;
    return { data: { folder_id: "f1" } };
  };

  clickDelete();
  await settle();

  expect(document.body.textContent).not.toContain("Contracts");
  expect(document.body.textContent).toContain("Lease");
});

it("tells that a folder was not deleted", async () => {
  vi.spyOn(console, "error").mockImplementation(() => {});
  answerDelete = () => Promise.reject(new Error("Folder not found"));

  clickDelete();
  await settle();

  expect(alert).toHaveBeenCalledWith("Failed to delete folder. Please try again.");
});

// A folder of another organization, or one that is deleted.
it("tells that the folder of the address is not there", async () => {
  unmount(library);
  Object.assign(location, { params: { id: "f2" }, url: new URL("http://localhost/templates/f2/folder") });
  library = mount(TemplateLibrary, { target: document.body });
  await settle();

  expect(document.body.textContent).toContain("Not found");
  expect(document.body.textContent).not.toContain("/..");
  Object.assign(location, { params: {}, url: new URL("http://localhost/templates") });
});
