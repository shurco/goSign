import { createRawSnippet, flushSync, mount, unmount, type ComponentProps } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import Dialog from "../Dialog.svelte";

type Props = ComponentProps<typeof Dialog>;

let opener: HTMLButtonElement;
let props: Props;
let component: ReturnType<typeof mount> | undefined;

const dialog = () => document.querySelector("dialog")!;
const submit = () => dialog().querySelector<HTMLButtonElement>('[type="submit"]')!;

const settle = async (): Promise<void> => {
  await new Promise((resolve) => setTimeout(resolve));
  flushSync();
};

function open(extra: Partial<Props> = {}): void {
  const state: Props = $state({
    open: false,
    title: "Delete the organization?",
    confirm: "Delete",
    onconfirm: () => {},
    ...extra
  });
  props = state;
  component = mount(Dialog, { target: document.body, props });
  flushSync();
  opener.focus();
  props.open = true;
  flushSync();
}

function close(): void {
  if (component) {
    unmount(component);
    component = undefined;
    flushSync();
  }
}

beforeEach(() => {
  opener = document.body.appendChild(document.createElement("button"));
});

afterEach(() => {
  close();
  opener.remove();
});

it("opens as a modal window with a name and the focus on Cancel", () => {
  open({ danger: true });

  expect(dialog().open).toBe(true);
  const title = document.getElementById(dialog().getAttribute("aria-labelledby")!);
  expect(title?.textContent).toBe("Delete the organization?");
  expect(document.activeElement?.textContent).toBe("Cancel");
});

it("closes on Esc and gives the focus back", async () => {
  open();
  document.activeElement!.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true }));
  await settle();

  expect(props.open).toBe(false);
  expect(dialog().open).toBe(false);
  expect(document.activeElement).toBe(opener);
});

it("gives the focus back when the window is taken off the page while open", () => {
  open();
  close();
  expect(document.activeElement).toBe(opener);
});

it("runs the action once, waits for it and closes", async () => {
  let finish = (): void => {};
  const onconfirm = vi.fn(() => new Promise<void>((resolve) => (finish = resolve)));
  open({ onconfirm });

  submit().click();
  await settle();
  submit().click();
  document.activeElement!.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true }));
  await settle();
  expect(onconfirm).toHaveBeenCalledOnce();
  expect(props.open).toBe(true);

  finish();
  await settle();
  expect(props.open).toBe(false);
});

it("stays open when the action returns false", async () => {
  open({
    onconfirm: async () => false,
    children: createRawSnippet(() => ({ render: () => "<p>The name does not match</p>" }))
  });
  submit().click();
  await settle();

  expect(props.open).toBe(true);
  expect(submit().getAttribute("aria-disabled")).toBeNull();
  expect(dialog().textContent).toContain("The name does not match");
});
