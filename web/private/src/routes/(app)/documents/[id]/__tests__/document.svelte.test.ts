import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { useCurrentUser } from "@/composables/useCurrentUser.svelte";
import { setLocale } from "@/i18n/index.svelte";
import { ApiError } from "@/services/api";
import { dismiss } from "@/ui/toast.svelte";
import Page from "../+page.svelte";
import { permissionsOf } from "@/utils/__tests__/permissions";

const apiGet = vi.hoisted(() => vi.fn());
const apiPost = vi.hoisted(() => vi.fn());
const apiPatch = vi.hoisted(() => vi.fn());
const fetchWithAuth = vi.hoisted(() => vi.fn());

vi.mock("$app/state", () => ({ page: { params: { id: "d1" }, url: new URL("http://localhost/documents/d1") } }));
vi.mock("@/services/api", async (original) => ({
  ...(await original<typeof import("@/services/api")>()),
  apiGet,
  apiPost,
  apiPatch
}));
vi.mock("@/utils/auth", () => ({ fetchWithAuth }));

let shown: ReturnType<typeof mount> | undefined;

const signer = (id: string, over: object = {}) => ({
  id,
  role_id: "r1",
  name: id,
  email: `${id}@example.test`,
  phone: "",
  delivery: "email",
  state: "invited",
  invited_at: "2026-12-20T10:00:00Z",
  opened_at: null,
  signed_at: null,
  declined_at: null,
  decline_reason: "",
  ip: "",
  location: "",
  ...over
});

const document_ = (over: object = {}) => ({
  id: "d1",
  title: "Lease",
  status: "sent",
  sealed: false,
  timezone: "UTC",
  expires_at: null,
  created_at: "2026-12-20T09:00:00Z",
  form: null,
  signers: [signer("ann", { state: "signed", signed_at: "2026-12-20T11:00:00Z" }), signer("bob")],
  ...over
});

const event = (seq: number, type: string, over: object = {}) => ({
  seq,
  type,
  at: "2026-12-20T10:00:00Z",
  signer_id: null,
  actor: null,
  ip: "",
  data: null,
  ...over
});

interface Served {
  doc?: object;
  events?: object[];
  chain?: object;
  role?: string;
}

async function settle(): Promise<void> {
  await vi.advanceTimersByTimeAsync(0);
  flushSync();
}

async function open(served: Served = {}): Promise<void> {
  apiGet.mockImplementation(async (path: string) => {
    if (path === "/users/me") {
      const role = served.role ?? "member";
      return { data: { user: {}, organization: { role }, permissions: permissionsOf(role) } };
    }
    return path.endsWith("/events")
      ? { data: { items: served.events ?? [event(1, "document.created")], chain: served.chain ?? { ok: true } } }
      : { data: document_(served.doc) };
  });
  await useCurrentUser().loadUserData();
  shown = mount(Page, { target: document.body });
  await settle();
}

const actions = () =>
  [...document.querySelectorAll(".bar > .actions > .button")].map((found) => found.textContent!.trim());
const button = (text: string) =>
  [...document.querySelectorAll("button")].find((found) => found.textContent?.trim() === text)!;
const reads = () => apiGet.mock.calls.filter(([path]) => path === "/documents/d1").length;

beforeEach(() => {
  vi.useFakeTimers();
  vi.clearAllMocks();
  setLocale("en");
});

afterEach(() => {
  vi.unstubAllEnvs();
  dismiss();
  if (shown) {
    unmount(shown);
  }
  shown = undefined;
  document.body.innerHTML = "";
  vi.useRealTimers();
});

const WRITER = {
  draft: ["Finish"],
  sent: ["Remind", "Link", "Revoke"],
  completed: ["Download PDF", "Link", "Verify"],
  declined: ["Repeat"],
  expired: ["Repeat"],
  voided: ["Repeat"]
};
const VIEWER = { draft: [], sent: [], completed: ["Download PDF", "Verify"], declined: [], expired: [], voided: [] };

it.each(
  Object.keys(WRITER).flatMap((status) =>
    ["viewer", "member", "admin", "owner"].map((role) => [status as keyof typeof WRITER, role] as const)
  )
)("offers for a %s document to a %s what may be done", async (status, role) => {
  await open({ role, doc: { status, sealed: status === "completed" } });

  expect(actions()).toEqual((role === "viewer" ? VIEWER : WRITER)[status]);
});

it.each([
  [1, true],
  [6, false]
])("takes no reminder %d min after an email: disabled %s", async (minutes, disabled) => {
  const at = new Date(Date.now() - minutes * 60_000).toISOString();
  await open({ events: [event(1, "signer.invited", { signer_id: "bob", at })] });

  expect(button("Remind").disabled).toBe(disabled);
});

it("says that a foreign document is not found", async () => {
  apiGet.mockRejectedValue(new ApiError(404, "Document not found", "not_found"));
  shown = mount(Page, { target: document.body });
  await settle();

  expect(document.querySelector("h1")?.textContent).toBe("There is no such page");
});

it("tells how many have signed, the history from the newest, the zone and a whole journal", async () => {
  // The document says UTC; the page writes every time by the clock of the device
  vi.stubEnv("TZ", "Europe/Berlin");
  await open({
    events: [event(1, "document.created"), event(2, "document.voided", { data: { reason: "wrong sum" } })]
  });
  const titles = [...document.querySelectorAll(".history li b")].map((title) => title.textContent);

  expect(document.body.textContent).toContain("Signed: 1 of 2");
  expect(titles).toEqual(["Document revoked", "Document created"]);
  expect(document.body.textContent).toContain("Reason: wrong sum");
  expect(document.body.textContent).toContain("Time zone: Europe/Berlin");
  expect(document.body.textContent).toContain("The journal is intact");
});

it("names the event at which the journal was changed", async () => {
  await open({ chain: { ok: false, broken_at: 7 } });

  expect(document.body.textContent).toContain("The journal was changed, event 7");
});

it("reads the page again every 30 seconds while it is seen", async () => {
  await open();
  expect(reads()).toBe(1);

  await vi.advanceTimersByTimeAsync(30_000);
  expect(reads()).toBe(2);
});

it("waits for the finished file after 2, 5 and 10 seconds, then on a press", async () => {
  await open({ doc: { status: "completed" } });
  expect(document.body.textContent).toContain("Preparing the PDF");

  for (const [delay, expected] of [
    [2000, 2],
    [5000, 3],
    [10_000, 4]
  ]) {
    await vi.advanceTimersByTimeAsync(delay);
    expect(reads()).toBe(expected);
  }
  flushSync();
  button("Check again").click();
  await settle();
  expect(reads()).toBe(5);
});

it("tells why there is no file and asks for it again", async () => {
  fetchWithAuth.mockImplementation(async () => new Response(JSON.stringify({ code: "seal_failed" }), { status: 409 }));
  apiPost.mockResolvedValue({ data: {} });
  await open({
    doc: { status: "completed" },
    events: [event(1, "document.seal_failed", { data: { reason: "too_large" } })]
  });
  await settle();

  expect(document.body.textContent).toContain("The document is too large.");
  button("Make it again").click();
  await settle();

  expect(apiPost).toHaveBeenCalledExactlyOnceWith("/documents/d1/seal");
  expect(document.body.textContent).toContain("Preparing the PDF");
});

it("does not revoke without a reason", async () => {
  apiPost.mockResolvedValue({ data: {} });
  await open();

  button("Revoke").click();
  await settle();
  const form = document.querySelector<HTMLFormElement>("dialog[open] form")!;
  form.requestSubmit();
  await settle();

  expect(apiPost).not.toHaveBeenCalled();
  const reason = form.querySelector("textarea")!;
  reason.value = "wrong sum";
  reason.dispatchEvent(new Event("input", { bubbles: true }));
  form.requestSubmit();
  await settle();

  expect(apiPost).toHaveBeenCalledExactlyOnceWith("/documents/d1/void", { reason: "wrong sum" });
});

it("warns before an address is corrected, and does not send the old phone number", async () => {
  apiPatch.mockResolvedValue({ data: {} });
  await open({ doc: { signers: [signer("bob", { phone: "+15550101" })] } });

  button("Correct the address").click();
  await settle();
  const form = document.querySelector<HTMLFormElement>("dialog[open] form")!;
  expect(form.textContent).toContain("The old link will stop working");
  form.requestSubmit();
  await settle();

  expect(apiPatch).toHaveBeenCalledExactlyOnceWith("/documents/d1/signers/bob", {
    name: "bob",
    email: "bob@example.test",
    phone: ""
  });
});

it("asks for a link only on a press, and shows signers without a name by address and role", async () => {
  const writeText = vi.fn();
  vi.stubGlobal("navigator", { ...navigator, clipboard: { writeText } });
  apiPost.mockResolvedValue({ data: { link: "https://sign.example.test/s/abc" } });
  await open({
    doc: { form: { roles: [{ id: "r1", name: "Tenant" }] }, signers: [signer("bob", { name: "" })] }
  });

  button("Link").click();
  await settle();
  const window_ = document.querySelector("dialog[open]")!;
  expect(window_.textContent).toContain("bob@example.test");
  expect(window_.textContent).toContain("Tenant");
  expect(apiPost).not.toHaveBeenCalled();

  button("Copy").click();
  await settle();

  expect(apiPost).toHaveBeenCalledExactlyOnceWith("/documents/d1/signers/bob/link");
  expect(writeText).toHaveBeenCalledExactlyOnceWith("https://sign.example.test/s/abc");
  vi.unstubAllGlobals();
});
