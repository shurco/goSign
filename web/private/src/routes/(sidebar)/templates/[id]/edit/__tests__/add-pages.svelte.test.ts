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
  apiPost: async () => {
    calls.push("POST");
    return { data: template() };
  },
  apiUrl: (path: string) => path,
  extractErrorMessage: (data: { message: string }) => data.message
}));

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

  it("stops and shows the error when the save fails", async () => {
    await submitAddPages();

    answerSave(new Response('{"message":"template is locked"}', { status: 409 }));
    await vi.waitFor(() => expect(document.body.textContent).toContain("template is locked"));
    expect(calls).toEqual(["PUT"]);
  });
});
