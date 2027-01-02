import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import type { Batch } from "@/components/batches/batches";
import { useCurrentUser } from "@/composables/useCurrentUser.svelte";
import { setLocale } from "@/i18n/index.svelte";
import { ApiError } from "@/services/api";
import { address } from "../../../templates/__tests__/address.svelte";
import Page from "../+page.svelte";
import { permissionsOf } from "@/utils/__tests__/permissions";

const apiGet = vi.hoisted(() => vi.fn());
const apiPost = vi.hoisted(() => vi.fn());
const apiPut = vi.hoisted(() => vi.fn());
const goto = vi.hoisted(() => vi.fn());

vi.mock("$app/state", async () => ({
  page: (await import("../../../templates/__tests__/address.svelte")).address
}));
vi.mock("$app/navigation", () => ({ goto }));
vi.mock("@/services/api", async (original) => ({
  ...(await original<typeof import("@/services/api")>()),
  apiGet,
  apiPost,
  apiPut
}));

const contact = (part: "name" | "email") => ({
  key: `signer.r.${part}`,
  type: `signer_${part}`,
  role_id: "r",
  role: "Employee",
  name: "",
  required: true
});

const batch = (over: Partial<Batch> = {}): Batch => ({
  id: "b1",
  template_id: "t1",
  template_name: "Consent",
  file_name: "people.csv",
  state: "draft",
  total: 10,
  counts: { ready: 0, invalid: 0, sent: 0, failed: 0, cancelled: 0 },
  created_at: "2027-01-01T10:00:00Z",
  columns: ["Full name", "Email", "Team"],
  sample: ["Ann", "ann@example.com", "Legal"],
  targets: [contact("name"), contact("email")],
  mapping: {},
  data_erased_at: null,
  ...over
});

const checked = () =>
  batch({
    state: "checked",
    mapping: { "signer.r.name": 0, "signer.r.email": 1 },
    counts: { ready: 8, invalid: 2, sent: 0, failed: 0, cancelled: 0 }
  });

const running = () => batch({ state: "running", counts: { ready: 5, invalid: 2, sent: 3, failed: 0, cancelled: 0 } });

let shown: ReturnType<typeof mount> | undefined;
let role = "member";
let stored: Batch;

async function settle(): Promise<void> {
  await vi.advanceTimersByTimeAsync(0);
  flushSync();
}

async function open(query = ""): Promise<void> {
  address.url.href = `http://localhost/documents/import${query}`;
  await useCurrentUser().loadUserData();
  shown = mount(Page, { target: document.body });
  await settle();
}

const button = (text: string) =>
  [...document.querySelectorAll("button")].find((found) => found.textContent?.trim() === text);
// As it is shown: the line breaks of the markup are spaces there
const text = () => (document.body.textContent ?? "").replace(/\s+/g, " ");
const selects = () => [...document.querySelectorAll("select")];

async function press(label: string): Promise<void> {
  button(label)!.click();
  await settle();
}

function choose(select: HTMLSelectElement, value: string): void {
  select.value = value;
  select.dispatchEvent(new Event("change", { bubbles: true }));
  flushSync();
}

function attach(file: File): void {
  const input = document.querySelector<HTMLInputElement>('input[type="file"]')!;
  Object.defineProperty(input, "files", { value: [file], configurable: true });
  input.dispatchEvent(new Event("change", { bubbles: true }));
  flushSync();
}

const csv = () => new File(["Full name,Email\nAnn,ann@example.com"], "people.csv", { type: "text/csv" });

beforeEach(() => {
  vi.useFakeTimers();
  vi.clearAllMocks();
  setLocale("en");
  role = "member";
  stored = batch();
  goto.mockImplementation(async (to: string) => {
    (document.activeElement as HTMLElement | null)?.blur(); // as SvelteKit does on a navigation
    address.url.href = new URL(to, "http://localhost").href;
  });
  apiGet.mockImplementation(async (path: string) => {
    if (path === "/users/me") {
      const organization = { id: "o1", role, timezone: "UTC" };
      const user = { first_name: "Me", last_name: "Myself", email: "me@example.com" };
      return { data: { user, organization, permissions: permissionsOf(role), mail_ready: true } };
    }
    if (path.startsWith("/templates")) {
      return { data: { items: [{ id: "t1", name: "Consent" }], next_cursor: "" } };
    }
    if (path.startsWith("/batches/b1/rows")) {
      const errors = [{ target: "signer.r.email", code: "invalid_email", message: "English" }];
      const rows = [3, 5].map((row) => ({ row, state: "invalid", data: ["Mira", "mira@example", ""], errors }));
      return { data: { items: rows, next_cursor: "" } };
    }
    if (path === "/batches") {
      return { data: { items: [running()], next_cursor: "" } };
    }
    return { data: stored };
  });
  apiPost.mockImplementation(async (path: string) => {
    if (path.endsWith("/start")) {
      stored = running();
    } else if (path.endsWith("/cancel")) {
      stored = batch({ state: "cancelled", counts: { ready: 0, invalid: 2, sent: 3, failed: 0, cancelled: 5 } });
    }
    return { data: stored };
  });
  apiPut.mockImplementation(async () => ({ data: (stored = checked()) }));
});

afterEach(() => {
  if (shown) {
    unmount(shown);
  }
  shown = undefined;
  document.body.innerHTML = "";
  vi.useRealTimers();
});

it("goes from a file with two bad rows of ten to sending the other eight", async () => {
  await open("?template=t1");
  attach(csv());
  await press("Next");

  expect(goto).toHaveBeenCalledWith("/documents/import?batch=b1");
  expect(document.activeElement).toBe(document.querySelector("div.body"));
  expect(selects().map((select) => select.value)).toEqual(["0", "1"]);
  expect(text()).toContain("Not used: «Team».");

  await press("Check");

  expect(apiPut).toHaveBeenCalledWith("/batches/b1/mapping", { mapping: { "signer.r.name": 0, "signer.r.email": 1 } });
  expect(text()).toContain("8 rows are ready. With errors: 2.");
  expect(text()).toContain("This is not an email address.");
  expect(text()).toContain("Employee: email: mira@example");

  await press("Continue without them");
  await press("Send 8 documents");

  expect(apiPost).toHaveBeenLastCalledWith("/batches/b1/start");
  expect(text()).toContain("Sent 3 of 8");
});

it("does not check rows while a signer has no column", async () => {
  await open("?batch=b1");
  choose(selects()[1], "");

  await press("Check");

  expect(apiPut).not.toHaveBeenCalled();
  expect(text()).toContain("Choose a column.");
});

it("asks for the encoding of a file that is not UTF-8 and sends it with the file", async () => {
  apiPost.mockRejectedValueOnce(new ApiError(422, "not UTF-8", "csv_encoding"));
  await open("?template=t1");
  attach(csv());

  await press("Next");
  expect(text()).toContain("The file is not UTF-8");

  await press("Continue");
  expect((apiPost.mock.calls[1][1] as FormData).get("encoding")).toBe("windows-1251");
});

it("follows the sending and stops it only after a question", async () => {
  stored = running();
  await open("?batch=b1");
  stored = batch({ state: "running", counts: { ready: 4, invalid: 2, sent: 4, failed: 0, cancelled: 0 } });
  await vi.advanceTimersByTimeAsync(2000);
  flushSync();

  expect(text()).toContain("Sent 4 of 8");

  await press("Stop sending");
  expect(apiPost).not.toHaveBeenCalled();

  await press("Stop");
  expect(apiPost).toHaveBeenCalledWith("/batches/b1/cancel");
  expect(text()).toContain("Sent: 3. Not sent: 5.");
});

it("lists the earlier bulk sends under the file", async () => {
  await open();

  const link = document.querySelector('a[href="/documents/import?batch=b1"]')!;
  expect(link.textContent).toContain("sent 3 of 8");
  expect(link.textContent).toContain("with errors: 2");
});

it.each(["", "?batch=b1"])("shows a viewer no bulk send at all, at %s", async (query) => {
  role = "viewer";
  await open(query);

  expect(document.querySelector("h1")?.textContent).toBe("You have no access to sending");
  expect(text()).toContain("Ask an owner or an administrator");
  expect(document.querySelector('input[type="file"]')).toBeNull();
  expect(apiGet.mock.calls.filter(([path]) => String(path).startsWith("/batches"))).toEqual([]);
});

it("names the list that is being sent and leads to it", async () => {
  stored = checked();
  const data = { id: "b2", file_name: "other.csv" };
  apiPost.mockRejectedValueOnce(new ApiError(409, "busy", "batch_running", data));
  await open("?batch=b1");

  await press("Continue without them");
  await press("Send 8 documents");

  expect(text()).toContain("Only one list is sent at a time.");
  expect(document.querySelector('a[href="/documents/import?batch=b2"]')!.textContent).toBe("Open «other.csv»");
  expect(button("Send 8 documents")).toBeDefined();
});

it("does not offer to send a list whose data is erased", async () => {
  stored = { ...checked(), data_erased_at: "2027-02-01T10:00:00Z" };
  await open("?batch=b1");

  expect(text()).toContain("the data of its rows was erased");
  expect(button("Continue without them")).toBeUndefined();
  expect(document.querySelector('a[href="/documents/import"]')).not.toBeNull();
});

it("says why a finished list has no data of its rows", async () => {
  const counts = { ready: 0, invalid: 2, sent: 7, failed: 1, cancelled: 0 };
  stored = batch({ state: "done", counts, data_erased_at: "2027-02-01T10:00:00Z" });
  await open("?batch=b1");

  expect(text()).toContain("7 documents sent");
  expect(text()).toContain("the data of the rows was erased");
  expect(apiGet).not.toHaveBeenCalledWith(expect.stringContaining("/rows"));
});
