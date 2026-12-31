import { flushSync, mount, unmount } from "svelte";
import { expect, it, vi } from "vitest";
import Submissions from "../+page.svelte";

// jsdom has no Web Animations API, which the modal transition uses
Element.prototype.animate = () => ({ cancel: () => {} }) as unknown as Animation;

vi.mock("$app/state", () => ({ page: { params: {}, url: new URL("http://localhost/submissions") } }));
vi.mock("$app/navigation", () => ({ goto: () => {} }));
const asked: string[] = [];
vi.mock("@/services/api", async (original) => ({
  ...(await original<typeof import("@/services/api")>()),
  apiGet: async (path: string) => {
    asked.push(path);
    if (path === "/templates/folders") {
      return { data: null };
    }
    if (path === "/templates/t1") {
      return { data: { submitters: [{ name: "Tenant" }] } };
    }
    const items = path === "/signing-links" ? [] : [{ id: "t1", name: "Lease" }];
    return { data: { items, total: items.length, limit: 100 } };
  }
}));

it("opens the send window for the template of the address", async () => {
  window.history.replaceState(null, "", "/submissions?template=t1");

  const page = mount(Submissions, { target: document.body });
  await new Promise((resolve) => setTimeout(resolve));
  flushSync();

  expect(asked).toContain("/templates/t1");
  expect(document.body.textContent).toContain("Tenant");

  void unmount(page);
  window.history.replaceState(null, "", "/");
});
