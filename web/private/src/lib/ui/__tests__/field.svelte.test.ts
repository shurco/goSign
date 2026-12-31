import { flushSync, mount, unmount, type ComponentProps } from "svelte";
import { afterEach, expect, it } from "vitest";
import Field from "../Field.svelte";

type Props = ComponentProps<typeof Field>;

let props: Props;
let component: ReturnType<typeof mount>;

function show(initial: Props): HTMLInputElement {
  const state = $state(initial);
  props = state;
  component = mount(Field, { target: document.body, props });
  flushSync();
  return control();
}

const control = () => document.querySelector<HTMLInputElement>("input, textarea, select")!;
const described = () =>
  control()
    .getAttribute("aria-describedby")!
    .split(" ")
    .map((id) => document.getElementById(id)?.textContent)
    .join("|");

function type(text: string): void {
  control().value = text;
  control().dispatchEvent(new Event("input", { bubbles: true }));
  flushSync();
}

afterEach(() => unmount(component));

it.each(["text", "textarea", "select"] as const)("names a %s and ties the hint and the error to it", (kind) => {
  show({ label: "City", value: "", type: kind, hint: "Where you live", options: [{ value: "", label: "-" }] });
  expect(control().labels?.[0].textContent).toBe("City");
  expect(control().getAttribute("aria-invalid")).toBeNull();

  props.error = "Write the city";
  flushSync();
  expect(control().getAttribute("aria-invalid")).toBe("true");
  expect(described()).toBe("Where you live|Write the city");
});

it("reads an error aloud: its place is on the page before the error", () => {
  show({ label: "City", value: "" });
  const place = document.querySelector('[aria-live="polite"]')!;
  expect(place.textContent).toBe("");

  props.error = "Write the city";
  flushSync();
  expect(place.textContent).toBe("Write the city");
});

it("gives what is typed to the page", () => {
  show({ label: "City", value: "Berlin" });
  expect(control().value).toBe("Berlin");
  type("Bern");
  expect(props.value).toBe("Bern");
});

it("shows and hides a password without losing it", () => {
  const input = show({ label: "Password", value: "secret", type: "password" });
  const button = document.querySelector("button")!;
  expect(input.type).toBe("password");

  button.click();
  flushSync();
  expect(input.type).toBe("text");
  expect(input.value).toBe("secret");
  expect(button.getAttribute("aria-label")).toBe("Hide: Password");

  button.click();
  flushSync();
  expect(input.type).toBe("password");
});

it("tells that a secret is saved", () => {
  show({ label: "Token", value: "", type: "password", saved: true });
  expect(described()).toContain("Leave empty to keep it");
});

it("draws the line only as a decoration", () => {
  show({ label: "Email", value: "", type: "email", ink: false });
  const line = document.querySelector("svg")!.closest('[aria-hidden="true"]');
  expect(line).not.toBeNull();
});
