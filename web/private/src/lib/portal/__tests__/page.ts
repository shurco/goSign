/** The signing page in jsdom, for tests that run with fake timers. */
import { flushSync, mount, unmount } from "svelte";
import { vi } from "vitest";
import Portal from "../Portal.svelte";

let component: ReturnType<typeof mount> | undefined;

export async function open(): Promise<void> {
  component = mount(Portal, { target: document.body, props: { token: "secret" } });
  await vi.advanceTimersByTimeAsync(0);
  flushSync();
}

export function close(): void {
  if (component) {
    unmount(component);
    component = undefined;
  }
}

export const button = (text: string) =>
  [...document.querySelectorAll("button")].find((found) => found.textContent?.trim() === text)!;

/** A screen takes no taps in its first moments */
export async function click(element: HTMLElement): Promise<void> {
  await vi.advanceTimersByTimeAsync(700);
  element.click();
  await vi.advanceTimersByTimeAsync(0);
  flushSync();
}

export const tap = (text: string) => click(button(text));

export function type(value: string): void {
  const input = document.querySelector("input")!;
  input.value = value;
  input.dispatchEvent(new Event("input", { bubbles: true }));
  flushSync();
}

export const heading = () => document.querySelector("h1")!.textContent!.trim();
