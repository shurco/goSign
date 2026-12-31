import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { setLocale } from "@/i18n/index.svelte";
import Page from "../+page.svelte";

const apiGet = vi.hoisted(() => vi.fn());

vi.mock("@/services/api", async (original) => ({
  ...(await original<typeof import("@/services/api")>()),
  apiGet
}));

let shown: ReturnType<typeof mount> | undefined;

const stats = {
  total_submissions: 4,
  completed_submissions: 1,
  in_progress_submissions: 1,
  pending_submissions: 1,
  total_templates: 1,
  total_submitters: 8
};

const event = (id: string, type: string, over: object = {}) => ({
  id,
  type,
  message: "Message of the server",
  document_name: "Lease",
  created_at: new Date().toISOString(),
  ...over
});

const refusal = event("d1:6", "submitter_declined", {
  signer_name: "Ann",
  ip: "192.0.2.7",
  location: "Paris",
  reason: "wrong sum"
});

beforeEach(async () => {
  vi.clearAllMocks();
  setLocale("en");
  apiGet.mockImplementation(async (path: string) => {
    if (path === "/stats") {
      return { data: stats };
    }
    return path.includes("cursor=")
      ? { data: { items: [event("d2:1", "submission_created")], next_cursor: "" } }
      : { data: { items: [refusal], next_cursor: "next" } };
  });
  shown = mount(Page, { target: document.body });
  await vi.waitFor(() => expect(document.querySelector("time")).not.toBeNull());
  flushSync();
});

afterEach(() => {
  unmount(shown!);
  shown = undefined;
  document.body.innerHTML = "";
});

it("shows the numbers of the organization", () => {
  const text = document.body.textContent!;

  expect(document.querySelector("h1")?.textContent?.trim()).toBe("4 sent");
  expect(text).toContain("1 template,");
  expect(text).toContain("8 signers");
  expect(text).toContain("25% of those sent");
});

it("tells of an event the signer, the place, the address and the reason", () => {
  const text = document.body.textContent!;

  expect(text).toContain("Ann: declined");
  expect(text).toContain("Paris, IP 192.0.2.7");
  expect(text).toContain("Reason: wrong sum");
  expect(document.querySelector('a[href="/submissions/d1/status"]')?.textContent).toBe("Lease");
});

it("adds the next part of the feed, and does not link a document that may be a draft", async () => {
  [...document.querySelectorAll("button")].find((b) => b.textContent?.trim() === "Show more")!.click();

  await vi.waitFor(() => expect(document.body.textContent).toContain("Document created"));
  expect(apiGet).toHaveBeenCalledWith("/events?limit=20&cursor=next");
  expect(document.querySelector('a[href="/submissions/d2/status"]')).toBeNull();
});
