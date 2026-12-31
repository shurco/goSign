import { flushSync } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { address } from "./address.svelte";
import { click, close, open, reset, settle, stored, text, type } from "./screen";
import { server } from "./backend";

vi.mock("$app/state", async () => ({ page: (await import("./address.svelte")).address }));
vi.mock("$app/navigation", async () => (await import("./backend")).navigation);
vi.mock("@/services/api", async (original) => (await import("./backend")).api(await original<object>()));

beforeEach(() => {
  reset();
  server.folders = [{ id: "f1", name: "Contracts" }];
  server.templates = [
    stored("Lease", { folder_id: "f1", category: "legal" }),
    stored("Offer", { category: "business" }),
    stored("Act", { category: "legal" })
  ];
});

afterEach(async () => {
  await close();
  vi.unstubAllGlobals();
});

const names = () => [...document.querySelectorAll("li h2")].map((heading) => heading.textContent?.trim());

it("restores the folder and the filter from the address, also after a step back", async () => {
  await open("?folder=f1&category=legal");

  expect(document.querySelector("h1")?.textContent).toBe("Contracts");
  expect(names()).toEqual(["Lease"]);
  expect(document.querySelector<HTMLInputElement>('input[type="radio"]:checked')?.value).toBe("legal");

  address.url.href = "http://localhost/templates";
  flushSync();

  expect(names()).toEqual(["Contracts", "Act", "Offer"]);
});

it("writes the filter and the search into the address", async () => {
  await open();

  document.querySelector<HTMLInputElement>('input[type="radio"][value="legal"]')!.click();
  await settle();
  type("Search templates...", "lea");

  expect(address.url.search).toBe("?category=legal&q=lea");
});

it("searches every folder and tells where a template lies", async () => {
  await open("?q=lease");

  expect(names()).toEqual(["Lease"]);
  expect(text()).toContain("Legal · Contracts");
});

it("tells that the folder of the address is not there", async () => {
  await open("?folder=other");

  expect(text()).toContain("Not found");
  expect(names()).toEqual([]);
});

it("moves the templates of a deleted folder to the root before the server does", async () => {
  await open();

  click("Delete");

  expect(names()).toEqual(["Act", "Lease", "Offer"]);
  expect(server.send).not.toHaveBeenCalled();
});

it("offers to add the first template to an empty library", async () => {
  server.folders = [];
  server.templates = [];
  await open();

  expect(text()).toContain("No templates yet");
  expect(document.querySelector('input[type="file"]')).not.toBeNull();
  expect(text()).toContain("New Folder");
});

it("makes a template of the sample for an empty library and opens its editor", async () => {
  vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response("%PDF-1.7")));
  server.folders = [];
  server.templates = [];
  server.send.mockResolvedValue({ data: { id: "s1" } });
  await open();

  click("Try the sample");

  await vi.waitFor(() => expect(address.url.pathname).toBe("/templates/s1/edit"));
  expect(server.send).toHaveBeenCalledExactlyOnceWith("POST", "/templates/from-file", expect.any(FormData));
});

it("gives a viewer of an empty library nothing to create with", async () => {
  server.role = "viewer";
  server.folders = [];
  server.templates = [];
  await open();

  expect(text()).toContain("No templates yet");
  expect(text()).not.toContain("Try the sample");
  expect(document.querySelector('input[type="file"]')).toBeNull();
});

it("gives a viewer nothing that changes templates, except favorites", async () => {
  server.role = "viewer";
  await open();

  for (const label of ["Send", "Editor", "New Folder", "Rename", "Delete"]) {
    expect(text()).not.toContain(label);
  }
  click("Act");
  await settle();

  expect(text()).toContain("View");
  expect(text()).not.toContain("Make a copy");
  expect(document.querySelector<HTMLInputElement>('input[aria-label="Name"]')?.readOnly).toBe(true);
});

it("sends a template by a swipe along its row", async () => {
  await open("?q=offer");
  const row = document.querySelector("li")!;

  for (const [type, clientX] of [
    ["pointerdown", 100],
    ["pointermove", 300],
    ["pointerup", 300]
  ] as const) {
    row.dispatchEvent(new PointerEvent(type, { bubbles: true, pointerType: "touch", isPrimary: true, clientX }));
  }

  expect(address.url.pathname + address.url.search).toBe(`/documents/new?template=${server.templates[1].id}`);
});
