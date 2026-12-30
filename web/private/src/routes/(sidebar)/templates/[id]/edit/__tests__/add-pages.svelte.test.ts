import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "@/services/api";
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
  fields: [
    { id: "f1", name: "Color", type: "select", submitter_id: "s1", options: [{ id: "o1", value: "Red" }] }
  ] as object[],
  schema: [{ attachment_id: "d1", name: "doc" }],
  documents: [
    { id: "d1", preview_images: [{ filename: "0.jpg", metadata: { width: 1, height: 1 }, url: "/p", thumb_url: "/t" }] }
  ]
});

let loaded: () => object = template;

vi.mock("@/services/api", () => ({
  apiGet: async () => ({ data: loaded() }),
  apiPost: () => {
    calls.push("POST");
    return new Promise(() => {}); // the upload is still running when a test ends
  },
  apiUrl: (path: string) => path,
  rateLimitText: () => null,
  extractErrorMessage: (data: { message: string }) => data.message,
  ApiError: class extends Error {
    constructor(
      public status: number,
      message: string
    ) {
      super(message);
    }
  }
}));

const fieldRows = () => document.querySelectorAll("[data-uuid]").length;

function press(init: KeyboardEventInit): void {
  for (const type of ["keydown", "keyup"]) {
    document.body.dispatchEvent(new KeyboardEvent(type, { bubbles: true, ...init }));
  }
  flushSync();
}

// jsdom does not enforce `inert`, so look for it on the way up. Svelte sets it as a property.
function isInert(element: Element): boolean {
  for (let node: HTMLElement | null = element as HTMLElement; node; node = node.parentElement) {
    if (node.inert) {
      return true;
    }
  }
  return false;
}

/** The controls that change a template and have no gate of their own: a select field's and the draw panel's. */
function ungatedControls(): Element[] {
  const byText = (text: string) =>
    [...document.querySelectorAll("button")].find(
      (b) => b.textContent?.trim() === text && !b.closest(".modal-overlay")
    );
  return [
    document.querySelector('input[placeholder="Option 1"]'),
    byText("×"),
    byText("+ Add option"),
    document.querySelector('button[title="Draw"]'),
    byText("Cancel")
  ].map((element) => {
    expect(element).toBeTruthy();
    return element as Element;
  });
}

// whether the browser was stopped from opening a file dropped on the element
function drop(target: Element): boolean {
  const event = new Event("drop", { bubbles: true, cancelable: true });
  Object.defineProperty(event, "dataTransfer", { value: { files: [] } });
  target.dispatchEvent(event);
  return event.defaultPrevented;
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
    loaded = template;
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

  it.each(["PUT", "POST"])("locks the editor while the %s is running", async (running) => {
    // something to redo, and the select field waiting to be drawn
    click("Number");
    press({ key: "z", ctrlKey: true });
    document.querySelector<HTMLButtonElement>('button[title="Draw"]')!.click();
    flushSync();
    expect(ungatedControls().filter(isInert)).toEqual([]);

    await submitAddPages();
    if (running === "POST") {
      answerSave(new Response("{}"));
      await vi.waitFor(() => expect(calls).toEqual(["PUT", "POST"]));
    }

    expect(ungatedControls().filter((element) => !isInert(element))).toEqual([]);
    expect(isInert(document.querySelector("#addPagesFileInput")!)).toBe(false);

    // `inert` does not stop handlers on window and document
    press({ key: "z", metaKey: true, shiftKey: true }); // redo
    expect(fieldRows()).toBe(2);
    press({ key: "Escape", code: "Escape" }); // cancels drawing, which removes the field
    expect(fieldRows()).toBe(2);
    press({ key: "z", ctrlKey: true }); // undo
    expect(fieldRows()).toBe(2);
  });

  it("unlocks the editor after a failed upload", async () => {
    await submitAddPages();
    answerSave(new Response('{"message":"template is locked"}', { status: 409 }));
    await vi.waitFor(() => expect(isInert(document.querySelector('input[placeholder="Option 1"]')!)).toBe(false));
  });

  it("keeps the browser from opening a file dropped on the modal during the upload", async () => {
    await submitAddPages();

    expect(drop(document.querySelector('label[for="addPagesFileInput"]')!)).toBe(true);
  });

  it("keeps the browser from opening a file dropped during the first upload", async () => {
    unmount(component);
    document.body.innerHTML = "";
    loaded = () => ({ ...template(), fields: [], schema: [], documents: [] });
    component = mount(EditPage, { target: document.body });
    await vi.waitFor(() => expect(document.querySelector("#templateEditFileInput")).not.toBeNull());

    const input = document.querySelector<HTMLInputElement>("#templateEditFileInput")!;
    Object.defineProperty(input, "files", { value: [new File(["%PDF"], "a.pdf", { type: "application/pdf" })] });
    input.dispatchEvent(new Event("change", { bubbles: true }));
    await vi.waitFor(() => expect(calls).toEqual(["POST"]));

    const zone = document.querySelector('label[for="templateEditFileInput"]')!;
    // an inert drop zone gets no drop event, and the browser opens the file
    expect(isInert(zone)).toBe(false);
    expect(drop(zone)).toBe(true);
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

// For a template of another organization the server answers the same as for a missing one.
it("shows no editor for a template that is not there", async () => {
  vi.spyOn(console, "error").mockImplementation(() => {});
  loaded = () => {
    throw new ApiError(404, "Template not found");
  };
  const component = mount(EditPage, { target: document.body });

  await vi.waitFor(() => expect(document.body.textContent).toContain("Not found"));
  expect(document.querySelector('input[type="file"]')).toBeNull();
  unmount(component);
});
