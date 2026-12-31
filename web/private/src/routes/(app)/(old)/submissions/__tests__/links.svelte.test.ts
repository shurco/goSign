import { flushSync, mount, unmount } from "svelte";
import { afterEach, expect, it, vi } from "vitest";
import { ApiError } from "@/services/api";
import Submissions from "../+page.svelte";

// jsdom has no Web Animations API, which the modal transition uses
Element.prototype.animate = () => ({ cancel: () => {} }) as unknown as Animation;

let signings: object[];
let templates: object[] = [];
let createdLinks: object[];
let sent: { submitters: object[] }; // the last request that creates a submission
let refusal: Error | undefined; // what the server says to it
let reload: Promise<void> | undefined; // holds the list back after a submission was created

vi.mock("$app/state", () => ({ page: { params: {}, url: new URL("http://localhost/submissions") } }));
vi.mock("$app/navigation", () => ({ goto: () => {} }));
vi.mock("@/services/api", async (original) => ({
  ...(await original<typeof import("@/services/api")>()),
  apiGet: async (path: string) => {
    if (path === "/signing-links") {
      await reload;
      return { data: { items: signings } };
    }
    if (path === "/templates/t1") {
      return { data: { submitters: [{ name: "First Party" }] } };
    }
    return { data: path === "/templates/folders" ? null : { items: templates, total: templates.length, limit: 100 } };
  },
  apiPost: async (_path: string, body: typeof sent) => {
    sent = body;
    if (refusal) {
      throw refusal;
    }
    return { data: { links: createdLinks } };
  }
}));

let page: Record<string, never>;

const settle = async (): Promise<void> => {
  await new Promise((resolve) => setTimeout(resolve));
  flushSync();
};

async function open(links: object): Promise<HTMLButtonElement | null> {
  const signing = {
    submission_id: "d1",
    template_id: "t1",
    template_name: "Lease",
    created_at: "2026-12-24",
    status: "pending",
    completed_count: 0,
    total_count: 1,
    ...links
  };
  signings = [signing, { ...signing, submission_id: "d2", template_name: "Offer" }];
  page = mount(Submissions, { target: document.body });
  await settle();
  expect(document.body.textContent).toContain("Lease");
  expect(document.body.textContent).toContain("Offer");
  return document.querySelector<HTMLButtonElement>('button[title="Signing links"]');
}

afterEach(() => {
  unmount(page);
  reload = undefined;
  refusal = undefined;
  vi.unstubAllGlobals();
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

it("offers the last changed template first", async () => {
  templates = [
    { id: "t1", name: "Oldest", updated_at: "2026-12-24T10:00:00Z" },
    { id: "t2", name: "Changed", updated_at: "2026-12-25T10:00:00.5Z" },
    { id: "t3", name: "New", updated_at: "2026-12-25T10:00:00Z" }
  ];
  await open({ submitters: [] });
  [...document.querySelectorAll("button")].find((b) => b.textContent?.trim() === "New Submission")!.click();
  await settle();

  const options = [...document.querySelectorAll("select option")].map((option) => option.textContent);
  expect(options).toEqual(["Select a template", "Changed", "New", "Oldest"]);
});

const click = async (text: string): Promise<void> => {
  [...document.querySelectorAll("button")].findLast((b) => b.textContent?.trim() === text)!.click();
  await settle();
};

/** Opens the page and chooses the template of a new submission. */
async function chooseTemplate(): Promise<void> {
  templates = [{ id: "t1", name: "Lease", updated_at: "2026-12-24T10:00:00Z" }];
  await open({ submitters: [] });
  await click("New Submission");
  const template = document.querySelector("select")!;
  template.value = "t1";
  template.dispatchEvent(new Event("change", { bubbles: true }));
  await settle();
}

it("shows the new links as the server gives them", async () => {
  createdLinks = [{ submitter_id: "s1", slug: "abc", direct_url: "https://app.example.com/s/abc" }];
  await chooseTemplate();
  expect(document.body.textContent).toContain("First Party");
  reload = new Promise(() => {});
  await click("Save");

  expect(document.querySelector<HTMLInputElement>("input[readonly]")?.value).toBe("https://app.example.com/s/abc");
  // The name of the role is not the name of a person.
  expect(sent.submitters).toEqual([{ name: "", email: "", phone: "" }]);
});

it("says why the server refuses a new submission", async () => {
  const alert = vi.fn();
  vi.stubGlobal("alert", alert);
  refusal = new ApiError(422, "The form has faults", "form_invalid", { fields: { f1: "Sum has no options" } });
  await chooseTemplate();
  await click("Save");

  expect(alert.mock.calls[0][0]).toContain("The form has faults\nSum has no options");
});
