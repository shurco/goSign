/** What the tests of the server settings do with a page: type, send a form, press a button. */
import { flushSync } from "svelte";
import { settle } from "./answers";

export const input = (name: string) => document.querySelector<HTMLInputElement>(`[name="${name}"]`)!;

export function type(name: string, value: string): void {
  input(name).value = value;
  input(name).dispatchEvent(new Event(input(name).tagName === "SELECT" ? "change" : "input", { bubbles: true }));
  flushSync();
}

export async function submit(form: HTMLFormElement): Promise<void> {
  form.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
  await settle();
}

export async function press(text: string): Promise<void> {
  [...document.querySelectorAll("button")].find((button) => button.textContent?.trim() === text)!.click();
  await settle();
}

export const shown = (): string => document.body.textContent ?? "";
