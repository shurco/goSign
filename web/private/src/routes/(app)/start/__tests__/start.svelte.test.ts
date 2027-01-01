import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { useCurrentUser } from "@/composables/useCurrentUser.svelte";
import { CHECKS } from "@/components/start/steps";
import { ApiError } from "@/services/api";
import Start from "../+page.svelte";
import { answers, profile, settle } from "../../settings/__tests__/answers";

const apiGet = vi.fn(async (path: string): Promise<{ data: unknown }> => {
  if (server[path] instanceof Error) {
    throw server[path];
  }
  return { data: server[path] };
});
let server: Record<string, unknown>;
let page: ReturnType<typeof mount>;

vi.mock("$app/navigation", () => ({ goto: vi.fn(), beforeNavigate: vi.fn() }));
vi.mock("@/services/api", async (original) => ({
  ...(await original<object>()),
  apiGet: (path: string) => apiGet(path)
}));

const status = (changed: Record<string, object> = {}) => ({
  ...Object.fromEntries(CHECKS.map((name) => [name, { status: "ok" }])),
  app_url: "https://docs.example.test",
  ...changed
});

/** A server that has just been installed: no mail, no brand, one person, no document */
const fresh = (): Record<string, unknown> => ({
  ...answers(),
  "/users/me": profile("owner", true),
  "/server/status": status({ smtp: { status: "warning", code: "not_configured" } }),
  "/server/settings": {
    email: {
      smtp_host: "",
      smtp_port: "",
      smtp_tls: "starttls",
      smtp_auth: "plain",
      smtp_user: "",
      smtp_pass_set: false,
      from_email: "",
      from_name: ""
    }
  },
  "/settings/branding": {
    branding: { name: "", color: "", sender_name: "", reply_to: "", email_footer: "" },
    organization_name: "Studio",
    logo: ""
  },
  "/members/invitations": { invitations: [] },
  "/documents?limit=1": { items: [], counts: { mine: 0, others: 0, draft: 2, archive: 0 } }
});

async function open(): Promise<void> {
  await useCurrentUser().loadUserData();
  page = mount(Start, { target: document.body });
  await settle();
  await settle();
}

const row = (id: string) => document.querySelector<HTMLButtonElement>(`[data-step="${id}"] h2 button`)!;
const skipIn = (id: string) =>
  [...document.querySelectorAll<HTMLButtonElement>(`[data-step="${id}"] button`)].find(
    (button) => button.textContent?.trim() === "Skip"
  )!;

beforeEach(() => {
  server = fresh();
  apiGet.mockClear();
});

afterEach(() => {
  unmount(page);
  vi.restoreAllMocks();
  document.body.innerHTML = "";
});

it("opens the first step that is not done and counts from the server", async () => {
  await open();

  expect(row("mail").getAttribute("aria-expanded")).toBe("true");
  // The address is https, the drafts are not a sent document
  expect(document.body.textContent).toContain("Done 1 of 5");
  expect(document.body.textContent).toContain("Server: 1 note");
});

it("goes to the next step on skip and does not remember it", async () => {
  await open();
  skipIn("mail").click();
  await settle();

  expect(row("mail").getAttribute("aria-expanded")).toBe("false");
  expect(row("address").getAttribute("aria-expanded")).toBe("true");
  expect(document.activeElement).toBe(row("address"));

  unmount(page);
  document.body.innerHTML = "";
  await open();
  expect(row("mail").getAttribute("aria-expanded")).toBe("true");
});

it("keeps what is typed in a step that is closed", async () => {
  await open();
  const host = document.querySelector<HTMLInputElement>('input[name="host"]')!;
  host.value = "smtp.example.test";
  host.dispatchEvent(new Event("input", { bubbles: true }));
  row("brand").click();
  flushSync();
  row("mail").click();
  flushSync();

  expect(document.querySelector<HTMLInputElement>('input[name="host"]')!.value).toBe("smtp.example.test");
});

it("shows what is set up", async () => {
  Object.assign(server, {
    "/server/status": status(),
    "/server/settings": { email: { smtp_host: "smtp.example.test", smtp_port: "25", from_email: "a@example.test" } },
    "/settings/branding": { branding: { name: "", color: "" }, organization_name: "Studio", logo_file_id: "f1" },
    "/members": { members: [{}, {}] },
    "/documents?limit=1": { items: [], counts: { mine: 0, others: 1, draft: 0, archive: 0 } }
  });
  await open();

  expect(document.body.textContent).toContain("Done 5 of 5");
  expect(document.body.textContent).toContain("smtp.example.test, port 25");
  expect(document.body.textContent).toContain("2 people");
  expect(document.body.textContent).toContain("The server works");
});

it("does not call mail set up while the server cannot use it", async () => {
  server["/server/settings"] = { email: { smtp_host: "localhost", smtp_port: "1025", from_email: "a@example.test" } };
  await open();

  expect(row("mail").getAttribute("aria-expanded")).toBe("true");
  expect(document.body.textContent).toContain("Done 1 of 5");
  expect(document.body.textContent).not.toContain("localhost, port 1025");
});

it("offers to check the server again after a failure", async () => {
  vi.spyOn(console, "error").mockImplementation(() => {});
  server["/server/status"] = new ApiError(500, "down");
  await open();

  expect(document.body.textContent).toContain("The state of the server could not be checked.");
});

it("is closed to who does not administer the server", async () => {
  server["/users/me"] = profile("owner");
  await open();

  expect(document.querySelector("[data-step]")).toBeNull();
  expect(apiGet).not.toHaveBeenCalledWith("/server/status");
});
