import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { useCurrentUser } from "@/composables/useCurrentUser.svelte";
import { field, form } from "@/editor/testing";
import { setLocale } from "@/i18n/index.svelte";
import { ApiError } from "@/services/api";
import { dismiss } from "@/ui/toast.svelte";
import Page from "../+page.svelte";
import { permissionsOf } from "@/utils/__tests__/permissions";

const address = vi.hoisted(() => ({ url: new URL("http://localhost/documents/new") }));
const goto = vi.hoisted(() => vi.fn());
const replaceState = vi.hoisted(() => vi.fn());
const apiGet = vi.hoisted(() => vi.fn());
const apiPost = vi.hoisted(() => vi.fn());
const apiPatch = vi.hoisted(() => vi.fn());

vi.mock("$app/state", () => ({ page: address }));
vi.mock("$app/navigation", () => ({ goto, replaceState }));
vi.mock("@/services/api", async (original) => ({
  ...(await original<typeof import("@/services/api")>()),
  apiGet,
  apiPost,
  apiPatch
}));

const roles = (...names: string[]) => names.map((name, i) => ({ id: `r${i + 1}`, name }));
const signed = (names: string[]) =>
  form(
    names.map((_, i) => field(`s${i + 1}`, "signature", { role_id: `r${i + 1}` })),
    { roles: roles(...names) }
  );

let shown: ReturnType<typeof mount> | undefined;
let server: {
  role: string;
  mail: boolean;
  template: ReturnType<typeof signed>;
  document: Record<string, unknown>;
  defaults: { expire_days: number; reminder_days: number[] };
};

const sentDocument = (delivery: "email" | "link") => ({
  data: { id: "d", signers: [{ id: "x", role_id: "r1", name: "Ann", email: "", delivery }] }
});

async function settle(): Promise<void> {
  await vi.advanceTimersByTimeAsync(0);
  flushSync();
}

async function open(query = "?template=t1"): Promise<void> {
  address.url = new URL(`/documents/new${query}`, "http://localhost");
  await useCurrentUser().loadUserData();
  shown = mount(Page, { target: document.body });
  await settle();
}

const buttons = () => [...document.querySelectorAll("button")];
const button = (text: string) => buttons().find((found) => found.textContent?.trim() === text);
const inputs = (type: string) => [...document.querySelectorAll<HTMLInputElement>(`input[type="${type}"]`)];
const posted = (path: string) => apiPost.mock.calls.filter(([to]) => to === path);

function type(input: HTMLInputElement, value: string): void {
  input.value = value;
  input.dispatchEvent(new Event("input", { bubbles: true }));
  flushSync();
}

// The cards of the signers: the page has other text inputs
const names = () =>
  [...document.querySelectorAll<HTMLInputElement>('fieldset input[type="text"]')].map((input) => input.value);

beforeEach(() => {
  vi.useFakeTimers();
  vi.clearAllMocks();
  sessionStorage.clear();
  setLocale("en");
  server = {
    role: "member",
    mail: true,
    template: signed(["Tenant"]),
    document: {},
    defaults: { expire_days: 0, reminder_days: [] }
  };
  apiGet.mockImplementation(async (path: string) => {
    if (path === "/users/me") {
      const organization = { id: "o1", role: server.role, timezone: "UTC" };
      const user = { first_name: "Me", last_name: "Myself", email: "me@x.test" };
      const permissions = permissionsOf(server.role);
      return { data: { user, organization, permissions, server_admin: false, mail_ready: server.mail } };
    }
    if (path === "/settings/documents") {
      return { data: server.defaults };
    }
    if (path === "/templates/t1") {
      return { data: { id: "t1", name: "Lease", content: server.template, documents: [] } };
    }
    if (path.startsWith("/templates")) {
      return { data: { items: [], next_cursor: "" } };
    }
    return { data: server.document };
  });
  apiPost.mockImplementation(async (path: string) => (path.endsWith("/send") ? sentDocument("email") : { data: {} }));
  apiPatch.mockResolvedValue({ data: {} });
});

afterEach(() => {
  dismiss();
  if (shown) {
    unmount(shown);
  }
  shown = undefined;
  document.body.innerHTML = "";
  vi.useRealTimers();
});

it("stores nothing for a page that was only opened", async () => {
  await open();
  await vi.advanceTimersByTimeAsync(15_000);

  expect(apiPost).not.toHaveBeenCalled();
});

it("makes one document from two quick presses", async () => {
  await open();
  type(inputs("email")[0], "a@x.test");

  button("Send")!.click();
  button("Send")!.click();
  await settle();

  expect(posted("/documents")).toHaveLength(1);
  expect(apiPost.mock.calls.filter(([path]) => String(path).endsWith("/send"))).toHaveLength(1);
  expect(goto).toHaveBeenCalledExactlyOnceWith("/documents?group=others");
});

it("repeats a lost first write with the same id and then changes the draft", async () => {
  await open();
  apiPost.mockRejectedValueOnce(new TypeError("offline"));
  type(inputs("text")[0], "Ann");
  await vi.advanceTimersByTimeAsync(1000);
  await vi.advanceTimersByTimeAsync(2000);

  const [first, second] = posted("/documents");
  expect(second[1].id).toBe(first[1].id);
  expect(apiPatch).toHaveBeenCalledExactlyOnceWith(`/documents/${first[1].id}`, expect.anything());
});

it("says what is missing and sends nothing", async () => {
  server.template = signed(["Tenant", "Owner"]);
  await open();
  type(inputs("email")[0], "a@x.test");

  button("Send")!.click();
  await settle();

  expect(document.querySelector(".problems")?.textContent).toContain("Signer 2: an email address is needed");
  expect(apiPost).not.toHaveBeenCalled();
});

it("follows the roles of a template that was changed in another tab and keeps the names", async () => {
  await open();
  type(inputs("text")[0], "Ann");

  server.template = signed(["Tenant", "Owner"]);
  document.dispatchEvent(new Event("visibilitychange"));
  await settle();

  expect(names()).toEqual(["Ann", ""]);
});

it("keeps the people on the way to the editor and back", async () => {
  await open();
  type(inputs("text")[0], "Ann");
  button("Add a signer in the editor")!.click();
  await settle();
  expect(goto).toHaveBeenCalledWith("/templates/t1/edit");

  unmount(shown!);
  document.body.innerHTML = "";
  server.document = { id: "d", status: "draft", title: "Lease", signers: [], form: null, message: "" };
  await open();

  expect(names()).toEqual(["Ann"]);
});

it("offers only links while the server cannot send emails", async () => {
  server.mail = false;
  apiPost.mockImplementation(async (path: string) => (path.endsWith("/send") ? sentDocument("link") : { data: {} }));
  await open();

  expect(button("Send")).toBeUndefined();
  button("Get links")!.click();
  await settle();

  expect(posted("/documents")[0][1].signers[0].delivery).toBe("link");
  expect(document.querySelector("dialog")?.open).toBe(true);
  expect(goto).not.toHaveBeenCalled();
});

it("gives the signers the colours of the editor, which stay with them when the order changes", async () => {
  server.template = signed(["Tenant", "Owner"]);
  await open();
  const tones = () =>
    [...document.querySelectorAll<HTMLElement>("fieldset[data-tone]")].map((card) => card.dataset.tone);
  expect(tones()).toEqual(["red", "lilac"]);

  document.querySelector<HTMLButtonElement>('button[aria-label="Down"]')!.click();
  flushSync();

  expect(tones()).toEqual(["lilac", "red"]);
});

it("repeats the form that was sent, not its template", async () => {
  const sent = signed(["Tenant"]);
  const ann = { id: "x", role_id: "r1", name: "Ann", email: "a@x.test", phone: "", position: 1 };
  server.document = { id: "a", status: "declined", title: "Lease", template_id: "t1", form: sent, signers: [ann] };
  await open("?from=a");
  button("Send")!.click();
  await settle();

  const [[, body]] = posted("/documents");
  expect(body).toMatchObject({ form: sent, title: "Lease" });
  expect(body.template_id).toBeUndefined();
  expect(body.id).not.toBe("a");
});

it("opens the page of a document that is not a draft any more", async () => {
  server.document = { id: "a", status: "sent", signers: [], form: signed(["Tenant"]) };
  await open("?draft=a");

  expect(goto).toHaveBeenCalledExactlyOnceWith("/documents/a", { replaceState: true });
});

it("says that there is no such draft", async () => {
  apiGet.mockImplementationOnce(async () => ({
    data: { user: {}, organization: { role: "member", timezone: "UTC" }, permissions: permissionsOf("member") }
  }));
  await useCurrentUser().loadUserData();
  apiGet.mockRejectedValue(new ApiError(404, "Document not found", "not_found"));
  address.url = new URL("http://localhost/documents/new?draft=none");
  shown = mount(Page, { target: document.body });
  await settle();

  expect(document.querySelector("h1")?.textContent).toBe("There is no such page");
});

it("asks for the document before it asks for people", async () => {
  await open("");

  expect(document.querySelector("h1")?.textContent).toBe("What are we sending?");
});

it("fills the card with the sender", async () => {
  await open();
  button("This is me")!.click();
  flushSync();

  expect(names()).toEqual(["Me Myself"]);
  expect(inputs("email")[0].value).toBe("me@x.test");
});

it("tells a viewer that there is no access", async () => {
  server.role = "viewer";
  await open();

  expect(document.querySelector("h1")?.textContent).toBe("You have no access to sending");
});

it("names a refused field without a name by what the editor calls it", async () => {
  await open();
  apiPost.mockImplementation(async (path: string) => {
    if (path.endsWith("/send")) {
      throw new ApiError(422, "no room", "fields_invalid", { fields: { s1: 'Field "s1" has no room' } });
    }
    return { data: {} };
  });
  server.template.fields[0].name = "";
  type(inputs("email")[0], "a@x.test");

  button("Send")!.click();
  await settle();

  expect(document.body.textContent).toContain('Field "Signature 1" has no room');
});

it("starts with the deadline and the reminders of the organization and sends them", async () => {
  vi.setSystemTime(new Date("2026-12-20T12:00:00Z"));
  server.defaults = { expire_days: 30, reminder_days: [3, 7] };
  await open();

  expect(inputs("date")[0].value).toBe("2027-01-19");
  expect(document.querySelector<HTMLInputElement>('[data-field="reminders"] input')!.value).toBe("3, 7");

  type(inputs("email")[0], "a@x.test");
  button("Send")!.click();
  await settle();

  const [, body] = posted("/documents")[0];
  expect(body.expires_at).toBe("2027-01-19T23:59:59.000Z");
  expect(body.reminder_days).toEqual([3, 7]);
});

it("does not send reminders that are not days", async () => {
  await open();
  type(inputs("email")[0], "a@x.test");
  type(document.querySelector<HTMLInputElement>('[data-field="reminders"] input')!, "tomorrow");

  button("Send")!.click();
  await settle();

  expect(document.querySelector(".problems")?.textContent).toContain("Write days from 1 to 365");
  expect(posted("/documents")).toHaveLength(0);
});

it("sends no deadline once the sender has cleared the date", async () => {
  server.defaults = { expire_days: 30, reminder_days: [] };
  await open();
  type(inputs("date")[0], "");
  type(inputs("email")[0], "a@x.test");

  button("Send")!.click();
  await settle();

  expect(posted("/documents")[0][1].expires_at).toBeNull();
});

it("does not store a day that has passed as no deadline", async () => {
  await open();
  type(inputs("date")[0], "2000-01-01");
  type(inputs("text")[0], "Ann");
  await vi.advanceTimersByTimeAsync(1000);

  expect(posted("/documents")).toHaveLength(1);
  expect(posted("/documents")[0][1].expires_at).toBeUndefined();
});
