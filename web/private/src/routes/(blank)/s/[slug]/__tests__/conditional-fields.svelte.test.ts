import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import SigningPage from "../+page.svelte";

vi.mock("$app/state", () => ({ page: { params: { slug: "abc" }, url: new URL("http://localhost/s/abc") } }));

// jsdom has no Web Animations API, which the drawer transition uses
Element.prototype.animate = () => ({ cancel: () => {} }) as unknown as Animation;

const field = (id: string, more: object = {}) => ({
  id,
  name: id,
  type: "text",
  submitter_id: "s1",
  areas: [],
  ...more
});
/** The rule "do this if the answer to `choice` is `value`". */
const when = (value: string, action: string) => ({
  condition_groups: [{ logic: "AND", action, conditions: [{ field_id: "choice", operator: "equals", value }] }]
});

let component: Record<string, unknown>;

async function open(fields: object[], draft: Record<string, string>): Promise<void> {
  const submitter = { id: "s1", name: "Ann", email: "ann@example.com", slug: "abc", status: "opened" };
  const data = { submitter, template: { id: "t1", name: "Invoice", fields, documents: [] }, draft };
  vi.stubGlobal("fetch", async () => new Response(JSON.stringify({ data })));
  component = mount(SigningPage, { target: document.body });
  await vi.waitFor(() => expect(dot("choice")).not.toBeNull());
}

const dot = (id: string) => document.querySelector<HTMLButtonElement>(`button[aria-label="${id}"]`);
const button = (text: string) =>
  [...document.querySelectorAll("button")].find((element) => element.textContent?.trim() === text);

function click(element: HTMLElement | null | undefined): void {
  element!.click();
  flushSync();
}

/** Opens the field and leaves it with this value. */
async function fill(id: string, value: string): Promise<void> {
  click(dot(id));
  await vi.waitFor(() => expect(dot(id)!.getAttribute("aria-current")).toBe("true"));
  const input = document.querySelector<HTMLInputElement>(".field-form-drawer input")!;
  input.value = value;
  input.dispatchEvent(new Event("input", { bubbles: true }));
  input.dispatchEvent(new FocusEvent("blur"));
  flushSync();
}

beforeEach(() => {
  vi.stubGlobal("localStorage", {
    getItem: (key: string) => (key === "signing_locale" ? "en" : null),
    setItem: () => {},
    removeItem: () => {}
  });
  vi.stubGlobal("confirm", () => true);
});

afterEach(() => {
  unmount(component);
  document.body.innerHTML = "";
  vi.unstubAllGlobals();
});

it("lets the signer sign after a field with an error is hidden", async () => {
  await open([field("choice"), field("details", { required: true, ...when("yes", "show") })], { choice: "yes" });
  await fill("details", "");
  expect(document.body.textContent).toContain("This field is required");
  expect(button("Sign")).toBeUndefined();

  await fill("choice", "no");
  expect(dot("details")).toBeNull();
  expect(button("Sign")).toBeDefined();
});

it("lets the signer sign after a field with an error is disabled", async () => {
  await open([field("choice"), field("sum", { type: "number", validation: { max: 10 }, ...when("no", "disable") })], {
    choice: "yes"
  });
  await fill("sum", "50");
  expect(button("Sign")).toBeUndefined();

  await fill("choice", "no");
  expect(dot("sum")).not.toBeNull();
  expect(button("Sign")).toBeDefined();
});

it("finds the unfilled fields after a reset hides the ones before", async () => {
  const fields = [
    field("extra1", when("yes", "show")),
    field("extra2", when("yes", "show")),
    field("choice"),
    field("note", { required: true }),
    field("last", { required: true })
  ];
  await open(fields, { choice: "yes", note: "a", last: "b" });
  click(dot("last"));
  click(button("Reset"));
  expect(dot("extra1")).toBeNull();

  click(button("Previous"));
  expect(dot("note")!.getAttribute("aria-current")).toBe("true");
  click(button("Next"));
  expect(dot("last")!.getAttribute("aria-current")).toBe("true");
});

it("lets the signer sign after an empty field with an error becomes optional", async () => {
  await open([field("choice"), field("details", when("yes", "require"))], { choice: "yes" });
  await fill("details", "");
  expect(button("Sign")).toBeUndefined();

  await fill("choice", "no");
  expect(dot("details")).not.toBeNull();
  expect(document.body.textContent).not.toContain("This field is required");
  expect(button("Sign")).toBeDefined();
});

it("does not let the signer sign with a wrong zero in an optional field", async () => {
  await open([field("choice"), field("sum", { type: "number", validation: { min: 1 } })], { choice: "yes" });
  await fill("sum", "0");
  expect(button("Sign")).toBeUndefined();
});

it("goes to the last unfilled field with no field open", async () => {
  const fields = [field("choice"), field("note", { required: true }), field("last", { required: true })];
  await open(fields, { choice: "yes" });
  await vi.waitFor(() => expect(dot("note")!.getAttribute("aria-current")).toBe("true"));
  window.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" }));
  flushSync();
  expect(dot("note")!.getAttribute("aria-current")).toBeNull();

  click(button("Previous"));
  expect(dot("last")!.getAttribute("aria-current")).toBe("true");
});
