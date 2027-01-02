// The verification page on the screen. The test file mocks $app/state.
import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, vi } from "vitest";
import { page } from "$app/state";
import Verify from "../+page.svelte";
import type { FileSignature, FileStatus } from "@/components/verify/report";

export const signature: FileSignature = {
  integrity: "passed",
  coverage: "passed",
  trust: "passed",
  revocation: "passed",
  level: "B-T",
  issued_here: false,
  name: "",
  name_in_certificate: true,
  signer: "Acme Ltd",
  organization: "",
  country: "",
  serial_number: "",
  issuer: "Test authority",
  signed_at: "2026-12-30T10:00:00Z",
  timestamp_at: null,
  expired_at: null,
  added_to_page: 0
};

export let sent: string[];
let answer: () => Response;
let mounted: ReturnType<typeof mount>;

export const answers = (next: () => Response): void => {
  answer = next;
};
export const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status });
export const text = () => document.body.textContent ?? "";

export const settle = async (): Promise<void> => {
  await new Promise((resolve) => setTimeout(resolve));
  flushSync();
};

export async function open(query = ""): Promise<void> {
  (page as unknown as { url: URL }).url = new URL(`http://localhost/verify${query}`);
  mounted = mount(Verify, { target: document.body });
  await settle();
}

export async function upload(): Promise<void> {
  const input = document.querySelector<HTMLInputElement>('input[type="file"]')!;
  Object.defineProperty(input, "files", { configurable: true, value: [new File(["%PDF-1.7"], "a.pdf")] });
  input.dispatchEvent(new Event("change", { bubbles: true }));
  await settle();
}

export async function check(
  status: FileStatus,
  signatures: FileSignature[] = [],
  document: object | null = null
): Promise<void> {
  answer = () => json({ data: { status, signatures, document } });
  await open();
  await upload();
}

/** The server that the page talks to, and a clean screen around every test. */
export function useScreen(): void {
  beforeEach(() => {
    sent = [];
    answer = () => json({});
    vi.stubGlobal("fetch", async (url: string) => {
      sent.push(url);
      return answer();
    });
  });

  afterEach(() => {
    unmount(mounted);
    vi.unstubAllGlobals();
  });
}
