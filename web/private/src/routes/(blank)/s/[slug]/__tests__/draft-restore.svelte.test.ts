import { flushSync, mount, unmount } from "svelte";
import { afterEach, expect, it, vi } from "vitest";
import SigningPage from "../+page.svelte";

vi.mock("$app/state", () => ({ page: { params: { slug: "abc" }, url: new URL("http://localhost/s/abc") } }));

const signing = {
  submitter: { id: "s1", name: "Ann", email: "ann@example.com", slug: "abc", status: "opened" },
  template: {
    id: "t1",
    name: "Invoice",
    fields: [{ id: "total", name: "Total", type: "number", submitter_id: "s1", areas: [] }],
    documents: []
  }
};

// jsdom has no Web Animations API, which the drawer transition uses
Element.prototype.animate = () => ({ cancel: () => {} }) as unknown as Animation;

let component: Record<string, unknown>;

afterEach(() => {
  unmount(component);
  document.body.innerHTML = "";
  vi.unstubAllGlobals();
});

// Drafts saved before formulas were removed hold numbers, which the inputs do not show.
it("shows a number restored from a draft", async () => {
  vi.stubGlobal("localStorage", {
    getItem: (key: string) => (key === "signing-draft-abc" ? '{"total":12.5}' : null),
    setItem: () => {},
    removeItem: () => {}
  });
  vi.stubGlobal("fetch", async () => new Response(JSON.stringify({ data: signing })));

  component = mount(SigningPage, { target: document.body });
  // the progress dot of the field opens its form
  await vi.waitFor(() => expect(document.querySelector('[aria-label="Total"]')).not.toBeNull());
  document.querySelector<HTMLButtonElement>('[aria-label="Total"]')!.click();
  flushSync();

  await vi.waitFor(() => expect(document.querySelector<HTMLInputElement>('input[type="number"]')?.value).toBe("12.5"));
});
