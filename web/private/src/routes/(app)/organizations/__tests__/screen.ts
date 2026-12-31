// What the tests of the two screens of organizations share.
import { flushSync, mount, unmount, type Component } from "svelte";

let screen: ReturnType<typeof mount> | undefined;

export const settle = async (): Promise<void> => {
  await new Promise((resolve) => setTimeout(resolve));
  flushSync();
};

export async function open(Page: Component): Promise<void> {
  screen = mount(Page, { target: document.body });
  await settle();
}

export function close(): void {
  if (screen) {
    unmount(screen);
    screen = undefined;
  }
  document.body.innerHTML = "";
}

export const button = (name: string, root: ParentNode = document): HTMLButtonElement | undefined =>
  [...root.querySelectorAll("button")].find(
    (b) => b.getAttribute("aria-label") === name || b.textContent?.trim() === name
  );

export async function click(name: string, root?: ParentNode): Promise<void> {
  button(name, root)!.click();
  await settle();
}

export async function type(selector: string, value: string): Promise<void> {
  const field = document.querySelector<HTMLInputElement>(selector)!;
  field.value = value;
  field.dispatchEvent(new Event("input", { bubbles: true }));
  await settle();
}

export async function send(selector: string): Promise<void> {
  document.querySelector<HTMLFormElement>(selector)!.requestSubmit();
  await settle();
}

export const text = () => document.body.textContent ?? "";
