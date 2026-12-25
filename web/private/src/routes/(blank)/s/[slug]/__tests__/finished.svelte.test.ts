import { mount, unmount } from "svelte";
import { afterEach, expect, it, vi } from "vitest";
import { t } from "@/i18n/index.svelte";
import SigningPage from "../+page.svelte";

vi.mock("$app/state", () => ({ page: { params: { slug: "abc" }, url: new URL("http://localhost/s/abc") } }));

let component: Record<string, unknown>;

/** Opens the page with the answer of the API about a finished signing: it has no more than this. */
function open(submitter: Record<string, string>, rest: Record<string, string>): void {
  const signing = { template: { name: "Invoice" }, submitter: { name: "Ann", ...submitter }, ...rest };
  vi.stubGlobal("localStorage", { getItem: () => null, setItem: () => {}, removeItem: () => {} });
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => new Response(JSON.stringify({ data: signing })))
  );
  component = mount(SigningPage, { target: document.body });
}

afterEach(() => {
  unmount(component);
  document.body.innerHTML = "";
  vi.unstubAllGlobals();
});

it("links the finished document to the API", async () => {
  open(
    { status: "completed", completed_at: "2026-12-25" },
    { submission_status: "completed", completed_document_url: "/public/sign/abc/document" }
  );
  await vi.waitFor(() =>
    expect(document.querySelector('a[target="_blank"]')?.getAttribute("href")).toBe("/v1/public/sign/abc/document")
  );
  expect(document.body.textContent).toContain("2026");
});

it("shows a declined document to a signer who has not answered", async () => {
  open({ status: "pending" }, { submission_status: "declined" });
  await vi.waitFor(() => expect(document.body.textContent).toContain(t("signing.declinedText")));
  expect(document.body.textContent).not.toContain(t("signing.declinedOn"));
  expect(document.querySelector("form, button")).toBeNull();
  expect(fetch).toHaveBeenCalledTimes(1); // there is nothing to open
});
