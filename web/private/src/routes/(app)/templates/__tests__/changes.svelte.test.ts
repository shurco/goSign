import { flushSync } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ApiError } from "@/services/api";
import { bar, flush, undo } from "@/ui/toast.svelte";
import { address } from "./address.svelte";
import { click, close, drop, leaveScreen, open, reset, settle, stored, type } from "./screen";
import { server } from "./backend";

vi.mock("$app/state", async () => ({ page: (await import("./address.svelte")).address }));
vi.mock("$app/navigation", async () => (await import("./backend")).navigation);
vi.mock("@/services/api", async (original) => (await import("./backend")).api(await original<object>()));

beforeEach(() => {
  reset();
  vi.spyOn(console, "error").mockImplementation(() => {});
});

afterEach(async () => {
  await close();
  vi.restoreAllMocks();
});

async function openRow(name: string): Promise<HTMLInputElement> {
  click(name);
  await settle();
  return document.querySelector<HTMLInputElement>('input[aria-label="Name"]')!;
}

async function leave(value: string): Promise<HTMLInputElement> {
  const field = type("Name", value);
  field.dispatchEvent(new Event("blur"));
  await settle();
  return field;
}

it("gives the focus back to the button that has opened the form of a folder", async () => {
  server.folders = [{ id: "f1", name: "Staff" }];
  await open();

  for (const label of ["Rename", "New Folder"]) {
    click(label);
    const field = document.querySelector<HTMLInputElement>('input[aria-label="Folder Name"]')!;
    field.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true }));
    await settle();
    expect(document.activeElement?.textContent?.trim()).toBe(label);
  }
});

it("sends no DELETE when a deletion is taken back", async () => {
  server.templates = [stored("Lease")];
  await open();
  await openRow("Lease");

  click("Delete");
  expect(document.querySelectorAll("li h2")).toHaveLength(0);
  undo();
  flushSync();
  await flush();

  expect(document.querySelectorAll("li h2")).toHaveLength(1);
  expect(server.send).not.toHaveBeenCalled();
});

it("keeps a deleted template hidden on a screen that is opened again during the countdown", async () => {
  server.templates = [stored("Lease")];
  await open();
  await openRow("Lease");
  click("Delete");
  const waiting = bar.undo;
  leaveScreen();

  await open();

  expect(document.querySelectorAll("li h2")).toHaveLength(0);
  expect(bar.undo).toBe(waiting);
  await flush();
  expect(server.send).toHaveBeenCalledExactlyOnceWith("DELETE", `/templates/${server.templates[0].id}`);
});

it("saves a new name when the field is left and takes back an empty one", async () => {
  server.templates = [stored("Lease")];
  await open();
  await openRow("Lease");

  expect((await leave("   ")).value).toBe("Lease");
  expect(server.send).not.toHaveBeenCalled();

  server.templates[0].name = "Rent";
  await leave(" Rent ");
  expect(server.send).toHaveBeenCalledExactlyOnceWith("PUT", `/templates/${server.templates[0].id}`, { name: "Rent" });
});

it("takes back a name that the server refuses", async () => {
  server.templates = [stored("Lease")];
  server.send.mockRejectedValue(new ApiError(500, "no", "internal"));
  await open();
  await openRow("Lease");

  expect((await leave("Rent")).value).toBe("Lease");
  expect(bar.notice?.error).toBe(true);
});

it("copies a template once, with a name that the server takes, and opens the copy", async () => {
  server.templates = [stored("🖋".repeat(255))];
  server.send.mockImplementation(async (_method, _path, body) => {
    server.templates.push(stored((body as { name: string }).name, { id: "copy" }));
    return { data: { id: "copy" } };
  });
  await open(`?open=${server.templates[0].id}`);

  click("Make a copy");
  click("Make a copy"); // a double press
  await settle();

  expect(server.send).toHaveBeenCalledOnce();
  expect([...server.templates[1].name].length).toBeLessThanOrEqual(255);
  expect(address.url.search).toBe("?open=copy");
});

const pdf = (name = "Lease.pdf", type = "application/pdf") => new File(["%PDF"], name, { type });

it.each([
  ["a file that is no PDF", pdf("photo.png", "image/png"), "Only PDF files are supported"],
  ["a file over the limit of the server", Object.defineProperty(pdf(), "size", { value: 51 << 20 }), "too large"]
])("explains %s and sends nothing", async (_case, file, reason) => {
  await open();

  await drop(file as File);

  expect(document.querySelector('[role="alert"]')?.textContent).toContain(reason);
  expect(document.querySelector("form")).toBeNull();
  expect(server.send).not.toHaveBeenCalled();
});

it("starts a template with a dropped PDF and tells why the server refuses it", async () => {
  server.send.mockRejectedValue(new ApiError(422, "no", "pdf_encrypted"));
  await open();
  await drop(pdf());
  expect(document.querySelector<HTMLInputElement>("form input")?.value).toBe("Lease");

  click("Create");
  await settle();

  expect(server.send).toHaveBeenCalledOnce();
  expect(document.querySelector('[role="alert"]')?.textContent).toContain("has a password");
  expect(address.url.pathname).toBe("/templates");
});

it("creates an empty template in the open folder and goes to its editor", async () => {
  server.folders = [{ id: "f1", name: "Contracts" }];
  server.send.mockImplementation(async (method) => ({ data: method === "POST" ? { id: "new" } : {} }));
  await open("?folder=f1");

  click("New template");
  await settle();
  type("Name", "Rent");
  click("Create");
  await settle();

  expect(server.send.mock.calls).toEqual([
    ["POST", "/templates", { name: "Rent", category: null }],
    ["PUT", "/templates/new/move", { folder_id: "f1" }]
  ]);
  expect(address.url.pathname).toBe("/templates/new/edit");
});
