/**
 * A server for the tests of the sections of an organization: it answers in place of fetch, so the
 * real requests and errors of services/api are used. Mock `@/utils/auth` with its fetchWithAuth.
 */
import { flushSync } from "svelte";
import { pageForm, settle } from "./answers";

export interface Call {
  method: string;
  url: string;
  body?: any;
}

/** Every request that changes something */
export const changes: Call[] = [];
/** How often each address has been read */
export const reads: string[] = [];

export const server = {
  answer: (_call: Call): Response | Promise<Response> => json({})
};

export const json = (body: object, status = 200): Response => new Response(JSON.stringify(body), { status });

export async function fetchWithAuth(url: string, { method = "GET", body }: RequestInit): Promise<Response> {
  const call = { method, url, body: body ? JSON.parse(body as string) : undefined };
  if (method === "GET") {
    reads.push(url);
  } else {
    changes.push(call);
  }
  return server.answer(call);
}

export function reset(): void {
  changes.length = 0;
  reads.length = 0;
  document.body.innerHTML = "";
}

export function button(text: string): HTMLButtonElement {
  return [...document.querySelectorAll("button")].find((b) => b.textContent?.trim() === text)!;
}

export async function click(text: string): Promise<void> {
  button(text).click();
  await settle();
}

export async function type(name: string, value: string): Promise<void> {
  const input = document.querySelector<HTMLInputElement>(`[name="${name}"]`)!;
  input.value = value;
  input.dispatchEvent(new Event("input", { bubbles: true }));
  flushSync();
}

export async function submit(): Promise<void> {
  pageForm()!.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
  await settle();
}
