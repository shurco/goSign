import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import SigningPage from "../+page.svelte";

vi.mock("$app/state", () => ({ page: { params: { slug: "abc" }, url: new URL("http://localhost/s/abc") } }));

// jsdom has no Web Animations API, which the drawer transition uses
Element.prototype.animate = () => ({ cancel: () => {} }) as unknown as Animation;

const consent = { version: "v1", texts: { en: "I agree to sign", de: "Ich stimme zu" } };

/** A document whose required note is filled in. The field "details" shows if the first signer chose "yes". */
const signing = {
  submitter: { id: "s2", name: "Ann", email: "ann@example.com", slug: "abc", status: "opened" },
  template: {
    id: "t1",
    name: "Invoice",
    fields: [
      { id: "choice", name: "Choice", type: "text", submitter_id: "s1", areas: [] },
      { id: "note", name: "Note", type: "text", required: true, submitter_id: "s2", areas: [] },
      {
        id: "details",
        name: "Details",
        type: "text",
        submitter_id: "s2",
        areas: [],
        condition_groups: [
          { logic: "AND", action: "show", conditions: [{ field_id: "choice", operator: "equals", value: "yes" }] }
        ]
      }
    ],
    documents: []
  },
  answers: {},
  draft: { note: "hello" },
  consent
};

const json = (body: unknown, status = 200): Response =>
  new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

let component: Record<string, unknown> | undefined;

/** Opens the page. `complete` is what the server says to the signature. */
function open(page: () => Response, complete: () => Response = () => json({ data: { slug: "abc" } })) {
  const request = vi.fn(async (url: string, _init?: RequestInit) => (url.endsWith("/complete") ? complete() : page()));
  vi.stubGlobal("fetch", request);
  component = mount(SigningPage, { target: document.body });
  return {
    text: () => document.body.textContent ?? "",
    alert: () => document.querySelector('[role="alert"]')?.textContent ?? "",
    /** The bodies of the sent signatures. */
    sent: () =>
      request.mock.calls.filter(([url]) => url.endsWith("/complete")).map(([, init]) => JSON.parse(String(init?.body)))
  };
}

const signButton = (): HTMLButtonElement | undefined =>
  [...document.querySelectorAll("button")].find((button) => button.textContent?.trim() === "Sign");
const checkbox = (): HTMLInputElement | null => document.querySelector('input[type="checkbox"]');

async function agree(): Promise<void> {
  await vi.waitFor(() => expect(checkbox()).not.toBeNull());
  checkbox()!.click();
  flushSync();
}

beforeEach(() => {
  vi.stubGlobal("localStorage", {
    getItem: (key: string) => (key === "signing_locale" ? "en" : null),
    setItem: () => {},
    removeItem: () => {}
  });
});

afterEach(() => {
  if (component) {
    unmount(component);
  }
  component = undefined;
  document.body.innerHTML = "";
  vi.unstubAllGlobals();
});

describe("a document that cannot be opened", () => {
  it.each([
    [404, { code: "not_found", message: "x" }, "Submission not found"],
    [410, { code: "expired", message: "x" }, "The deadline of this document has passed"],
    [410, { code: "voided", message: "x" }, "The sender has withdrawn this document"],
    [403, { code: "some_new_code", message: "Words of the server" }, "Words of the server"]
  ])("says why: %i %o", async (status, body, text) => {
    const page = open(() => json(body, status));
    await vi.waitFor(() => expect(page.text()).toContain(text));
  });

  it("tells a waiting signer the title and the sender", async () => {
    const data = { title: "Invoice", sender: "Acme" };
    const page = open(() => json({ code: "not_your_turn", message: "x", data }, 409));
    await vi.waitFor(() => expect(page.text()).toContain("It is not your turn yet"));
    expect(page.text()).toContain("Invoice (Acme)");
  });

  it("does not show a page of a proxy", async () => {
    const page = open(() => new Response("<html>Bad gateway</html>", { status: 502 }));
    await vi.waitFor(() => expect(page.text()).toContain("Submission not found"));
    expect(page.text()).not.toContain("Bad gateway");
  });
});

describe("consent", () => {
  it("is necessary, and goes to the server with the signature", async () => {
    const page = open(() => json({ data: signing }));
    await vi.waitFor(() => expect(page.text()).toContain("I agree to sign"));

    signButton()!.click();
    await vi.waitFor(() => expect(page.alert()).toContain("Agree to sign the document electronically"));
    expect(page.sent()).toEqual([]);

    await agree();
    signButton()!.click();
    await vi.waitFor(() => expect(page.sent()).toHaveLength(1));
    expect(page.sent()[0].consent).toEqual({ version: "v1", locale: "en" });
  });

  it("is given again to the text in another language", async () => {
    const page = open(() => json({ data: signing }));
    await agree();
    expect(checkbox()!.checked).toBe(true);

    const select = document.querySelector<HTMLSelectElement>("#signing-locale")!;
    select.value = "de";
    select.dispatchEvent(new Event("change", { bubbles: true }));
    await vi.waitFor(() => expect(page.text()).toContain("Ich stimme zu"));
    expect(checkbox()!.checked).toBe(false);

    select.value = "en"; // the language is shared by the tests of this file
    select.dispatchEvent(new Event("change", { bubbles: true }));
    flushSync();
  });
});

it("shows the faults of the fields and keeps the form", async () => {
  const fields = { note: "Too short", "*": "Unknown field" };
  const page = open(
    () => json({ data: signing }),
    () => json({ code: "fields_invalid", message: "x", data: { fields } }, 422)
  );
  await agree();
  signButton()!.click();

  await vi.waitFor(() => expect(page.alert()).toContain("Some answers are missing or wrong"));
  expect(page.alert()).toContain("Unknown field");
  await vi.waitFor(() => expect(page.text()).toContain("Too short"));
  expect(document.querySelector('[aria-label="Note"]')).not.toBeNull();

  // Only another answer can correct what the server refused.
  const input = document.querySelector<HTMLInputElement>(".field-form-drawer input")!;
  input.dispatchEvent(new FocusEvent("blur"));
  flushSync();
  expect(page.text()).toContain("Too short");
  input.value = "hello world";
  input.dispatchEvent(new Event("input", { bubbles: true }));
  flushSync();
  expect(page.text()).not.toContain("Too short");
});

it("uses the answers of earlier signers in conditions only", async () => {
  const page = open(() => json({ data: { ...signing, answers: { choice: "yes" } } }));
  await agree();
  expect(document.querySelector('[aria-label="Details"]')).not.toBeNull();
  signButton()!.click();
  await vi.waitFor(() => expect(page.sent()).toHaveLength(1));
  expect(page.sent()[0].fields).toMatchObject({ note: "hello" });
  expect(page.sent()[0].fields).not.toHaveProperty("choice");
});

it("hides a field whose condition is not met", async () => {
  open(() => json({ data: signing }));
  await vi.waitFor(() => expect(document.querySelector('[aria-label="Note"]')).not.toBeNull());
  expect(document.querySelector('[aria-label="Details"]')).toBeNull();
});
