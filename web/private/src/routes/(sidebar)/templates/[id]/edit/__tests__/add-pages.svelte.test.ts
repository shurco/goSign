import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import EditPage from "../+page.svelte";

// jsdom has no Web Animations API, which the modal transition uses
Element.prototype.animate = () => ({ cancel: () => {} }) as unknown as Animation;

const calls: string[] = [];
let answerSave: (response: Response) => void;

vi.mock("$app/state", () => ({ page: { params: { id: "t1" }, url: new URL("http://localhost/templates/t1/edit") } }));
vi.mock("$app/navigation", () => ({ beforeNavigate: () => {}, goto: () => {} }));
vi.mock("@/utils/auth", () => ({
  fetchWithAuth: (_url: string, options: RequestInit) => {
    calls.push(options.method as string);
    return new Promise<Response>((resolve) => (answerSave = resolve));
  }
}));

const template = () => ({
  id: "t1",
  name: "Contract",
  submitters: [{ id: "s1", name: "Signer 1" }],
  fields: [],
  schema: [{ attachment_id: "d1", name: "doc" }],
  documents: [{ id: "d1", preview_images: [{ filename: "0.jpg", metadata: { width: 1, height: 1 } }] }]
});

vi.mock("@/services/api", () => ({
  apiGet: async () => ({ data: template() }),
  apiPost: () => {
    calls.push("POST");
    return new Promise(() => {}); // the upload is still running when a test ends
  },
  apiUrl: (path: string) => path,
  extractErrorMessage: (data: { message: string }) => data.message
}));

const fieldRows = () => document.querySelectorAll("[data-uuid]").length;

function press(init: KeyboardEventInit): void {
  for (const type of ["keydown", "keyup"]) {
    document.body.dispatchEvent(new KeyboardEvent(type, { bubbles: true, ...init }));
  }
  flushSync();
}

const settle = () => new Promise((resolve) => setTimeout(resolve));

function click(text: string): void {
  const button = [...document.querySelectorAll("button")].find(
    (b) => b.textContent?.trim() === text || b.getAttribute("aria-label") === text
  );
  if (!button) {
    throw new Error(`no button "${text}"`);
  }
  button.click();
  flushSync();
}

async function submitAddPages(): Promise<void> {
  click("Add pages");
  const input = document.querySelector<HTMLInputElement>("#addPagesFileInput")!;
  Object.defineProperty(input, "files", { value: [new File(["%PDF"], "more.pdf", { type: "application/pdf" })] });
  input.dispatchEvent(new Event("change", { bubbles: true }));
  flushSync();
  click("Add"); // the submit button of the modal
  await vi.waitFor(() => expect(calls.length).toBeGreaterThan(0));
  await settle();
}

describe("template editor: add pages", () => {
  let component: Record<string, unknown>;

  beforeEach(async () => {
    calls.length = 0;
    // the editor's known Svelte dev warnings (bindings, ownership) drown the report
    vi.spyOn(console, "warn").mockImplementation(() => {});
    component = mount(EditPage, { target: document.body });
    await vi.waitFor(() => expect(document.querySelector('[aria-label="Add pages"]')).not.toBeNull());
    // an edit that is not saved yet
    click("Text");
  });

  afterEach(() => {
    unmount(component);
    document.body.innerHTML = "";
  });

  it("saves pending edits before the upload", async () => {
    await submitAddPages();
    expect(calls).toEqual(["PUT"]);

    answerSave(new Response("{}"));
    await vi.waitFor(() => expect(calls).toEqual(["PUT", "POST"]));
  });

  it("also saves edits made while a save was running, then uploads", async () => {
    click("Save");
    click("Number");
    await submitAddPages();
    expect(calls).toEqual(["PUT"]);

    answerSave(new Response("{}"));
    await vi.waitFor(() => expect(calls).toEqual(["PUT", "PUT"]));
    await settle();
    expect(calls).toEqual(["PUT", "PUT"]);

    answerSave(new Response("{}"));
    await vi.waitFor(() => expect(calls).toEqual(["PUT", "PUT", "POST"]));
  });

  it.each(["PUT", "POST"])("ignores edits while the %s is running", async (running) => {
    // something to redo, and a field waiting to be drawn
    click("Number");
    press({ key: "z", ctrlKey: true });
    document.querySelector<HTMLButtonElement>('button[title="Draw"]')!.click();
    flushSync();

    await submitAddPages();
    if (running === "POST") {
      answerSave(new Response("{}"));
      await vi.waitFor(() => expect(calls).toEqual(["PUT", "POST"]));
    }

    press({ key: "z", metaKey: true, shiftKey: true }); // redo
    expect(fieldRows()).toBe(1);
    press({ key: "Escape", code: "Escape" }); // cancels drawing, which removes the field
    expect(fieldRows()).toBe(1);
    press({ key: "z", ctrlKey: true }); // undo
    expect(fieldRows()).toBe(1);
    // no field palette to click
    expect([...document.querySelectorAll("button")].map((b) => b.textContent?.trim())).not.toContain("Number");
  });

  it("cannot be closed during the upload", async () => {
    await submitAddPages();

    expect(document.querySelector('[aria-label="Close"]')).toBeNull();
    press({ key: "Escape" });
    document.querySelector<HTMLElement>(".modal-overlay")!.click();
    flushSync();
    // an open modal locks the page scroll
    expect(document.body.style.overflow).toBe("hidden");

    answerSave(new Response('{"message":"template is locked"}', { status: 409 }));
    await vi.waitFor(() => expect(document.querySelector('[aria-label="Close"]')).not.toBeNull());
  });

  it("uploads when a queued save makes up for a failed one", async () => {
    click("Save");
    click("Number");
    await submitAddPages();

    answerSave(new Response('{"message":"try again"}', { status: 500 }));
    await vi.waitFor(() => expect(calls).toEqual(["PUT", "PUT"]));
    answerSave(new Response("{}"));
    await vi.waitFor(() => expect(calls).toEqual(["PUT", "PUT", "POST"]));
  });

  it("stops and shows the error when the save fails", async () => {
    await submitAddPages();

    answerSave(new Response('{"message":"template is locked"}', { status: 409 }));
    await vi.waitFor(() => expect(document.body.textContent).toContain("template is locked"));
    expect(calls).toEqual(["PUT"]);
  });
});
