import { flushSync, mount, unmount } from "svelte";
import { afterEach, expect, it, vi } from "vitest";
import SigningPage from "../+page.svelte";

vi.mock("$app/state", () => ({ page: { params: { slug: "abc" }, url: new URL("http://localhost/s/abc") } }));

let component: Record<string, unknown>;

afterEach(() => {
  unmount(component);
  document.body.innerHTML = "";
  vi.unstubAllGlobals();
});

// The sender knew only the address. Nobody can sign without a name.
it("asks a signer without a name for it", async () => {
  const submitter = { id: "s1", name: "", email: "ann@example.com", slug: "abc", status: "opened" };
  const request = vi.fn(
    async (_url: string, _init?: RequestInit) =>
      new Response(JSON.stringify({ data: { template: { name: "Invoice" }, submitter } }), {
        headers: { "Content-Type": "application/json" }
      })
  );
  vi.stubGlobal("localStorage", { getItem: () => null, setItem: () => {}, removeItem: () => {} });
  vi.stubGlobal("fetch", request);
  component = mount(SigningPage, { target: document.body });
  await vi.waitFor(() =>
    expect(document.querySelector('label[for="submitter-name"]')?.textContent).toContain("Full name")
  );

  const name = document.querySelector<HTMLInputElement>("#submitter-name")!;
  name.value = "Ann Lee";
  name.dispatchEvent(new Event("input", { bubbles: true }));
  flushSync();
  expect(document.querySelector<HTMLButtonElement>("form button")!.disabled).toBe(false);
  document.querySelector("form")!.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));

  await vi.waitFor(() => expect(request.mock.calls.some(([url]) => url === "/v1/public/sign/abc/update")).toBe(true));
  const update = request.mock.calls.find(([url]) => url.endsWith("/update"))!;
  expect(JSON.parse(String(update[1]?.body))).toEqual({ name: "Ann Lee", email: "ann@example.com" });
});
