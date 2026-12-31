// The routes of a signer. The token in the address is the only proof.
import { apiGet, apiPost, apiPut } from "@/services/api";
import type { Answers } from "@/editor/rules";
import type { SignData } from "./types";

const route = (token: string, tail = "") => `/sign/${encodeURIComponent(token)}${tail}`;

export async function loadDocument(token: string): Promise<SignData> {
  return (await apiGet<SignData>(route(token))).data;
}

export async function identify(token: string, name: string, email: string): Promise<void> {
  await apiPost(route(token, "/identify"), { name, email });
}

export async function markOpened(token: string): Promise<void> {
  await apiPost(route(token, "/open"));
}

/** The browser keeps a request alive after the page is gone only if its body is small. */
const KEEPALIVE_LIMIT = 60_000;

export async function saveDraft(token: string, values: Answers, leaving = false): Promise<void> {
  const small = new Blob([JSON.stringify(values)]).size < KEEPALIVE_LIMIT;
  await apiPut(route(token, "/draft"), { values }, leaving && small ? { keepalive: true } : undefined);
}
