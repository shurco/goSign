// The templates screen on the page, for the tests of this folder. A test file mocks `$app/state`,
// `$app/navigation` and `@/services/api` with `address.svelte.ts` and `backend.ts`.

import { flushSync, mount, unmount } from "svelte";
import { SvelteURL } from "svelte/reactivity";
import { useCurrentUser } from "@/composables/useCurrentUser.svelte";
import { dismiss, flush } from "@/ui/toast.svelte";
import Templates from "../+page.svelte";
import { address } from "./address.svelte";
import { server, type Stored } from "./backend";

let screen: ReturnType<typeof mount> | undefined;
let made = 0;

/** A template with an id of its own: what one test deletes stays hidden for the whole file */
export const stored = (name: string, fields: Partial<Stored> = {}): Stored => ({
  id: `t${++made}`,
  name,
  folder_id: "",
  ...fields
});

export const settle = async (): Promise<void> => {
  await new Promise((resolve) => setTimeout(resolve));
  flushSync();
};

export async function open(query = ""): Promise<void> {
  address.url = new SvelteURL(`/templates${query}`, "http://localhost");
  await useCurrentUser().loadUserData();
  screen = mount(Templates, { target: document.body });
  await settle();
}

/** Takes the screen away, as a step to another one does */
export function leaveScreen(): void {
  if (screen) {
    void unmount(screen);
    screen = undefined;
  }
  document.body.innerHTML = "";
}

export async function close(): Promise<void> {
  leaveScreen();
  await flush();
  dismiss();
}

export function reset(): void {
  server.templates = [];
  server.folders = [];
  server.role = "member";
  server.send.mockReset().mockResolvedValue({ data: {} });
}

export const text = () => document.body.textContent ?? "";

export function click(label: string): void {
  const found = [...document.querySelectorAll<HTMLElement>("button, a")].find(
    (item) => item.textContent?.trim() === label || item.getAttribute("aria-label") === label
  );
  found!.click();
  flushSync();
}

export function type(label: string, value: string): HTMLInputElement {
  const field = document.querySelector<HTMLInputElement>(`input[aria-label="${label}"]`)!;
  field.value = value;
  field.dispatchEvent(new Event("input", { bubbles: true }));
  flushSync();
  return field;
}

/** A file dropped anywhere in the window */
export async function drop(file: File): Promise<void> {
  const event = new Event("drop", { bubbles: true, cancelable: true });
  Object.assign(event, { dataTransfer: { types: ["Files"], files: [file] } });
  document.body.dispatchEvent(event);
  await settle();
}
