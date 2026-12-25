import { flushSync, mount, unmount } from "svelte";
import { afterEach, expect, it, vi } from "vitest";
import Submissions from "../+page.svelte";

let signing: object;

vi.mock("$app/state", () => ({ page: { params: {}, url: new URL("http://localhost/submissions") } }));
vi.mock("$app/navigation", () => ({ goto: () => {} }));
vi.mock("@/services/api", () => ({
  apiGet: async (path: string) => {
    if (path === "/signing-links") {
      return { data: { items: [signing] } };
    }
    return { data: path === "/templates/folders" ? null : { items: [], total: 0, limit: 100 } };
  },
  apiPost: async () => ({})
}));

let page: Record<string, never>;

const settle = async (): Promise<void> => {
  await new Promise((resolve) => setTimeout(resolve));
  flushSync();
};

async function open(links: object): Promise<HTMLButtonElement | null> {
  signing = {
    submission_id: "d1",
    template_id: "t1",
    template_name: "Lease",
    created_at: "2026-12-24",
    status: "pending",
    completed_count: 0,
    total_count: 1,
    ...links
  };
  page = mount(Submissions, { target: document.body });
  await settle();
  expect(document.body.textContent).toContain("Lease");
  return document.querySelector<HTMLButtonElement>('button[title="Signing links"]');
}

afterEach(() => {
  unmount(page);
});

it("shows the button with links", async () => {
  const button = await open({
    submitters: [{ id: "s1", name: "Ann", email: "", phone: "", slug: "abc", status: "pending" }],
    links: [{ submitter_id: "s1", slug: "abc", direct_url: "/s/abc" }]
  });

  expect(button).not.toBeNull();
});

// The server gives no links to a viewer.
it("hides the button without links", async () => {
  const button = await open({ submitters: [{ id: "s1", name: "Ann", email: "", phone: "", status: "pending" }] });

  expect(button).toBeNull();
  expect(document.body.innerHTML).not.toContain("undefined");
});
