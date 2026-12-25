import { mount, unmount } from "svelte";
import { expect, it, vi } from "vitest";
import SigningPage from "../+page.svelte";

vi.mock("$app/state", () => ({ page: { params: { slug: "abc" }, url: new URL("http://localhost/s/abc") } }));

it("links the finished document to the API", async () => {
  const signing = {
    submitter: { id: "s1", name: "Ann", email: "", slug: "abc", status: "completed", completed_at: "2026-12-25" },
    template: { id: "t1", name: "Invoice", fields: [], documents: [] },
    submission_status: "completed",
    completed_document_url: "/public/sign/abc/document"
  };
  vi.stubGlobal("localStorage", { getItem: () => null, setItem: () => {}, removeItem: () => {} });
  vi.stubGlobal("fetch", async () => new Response(JSON.stringify({ data: signing })));

  const component = mount(SigningPage, { target: document.body });
  await vi.waitFor(() =>
    expect(document.querySelector('a[target="_blank"]')?.getAttribute("href")).toBe("/v1/public/sign/abc/document")
  );
  unmount(component);
  vi.unstubAllGlobals();
});
