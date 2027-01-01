import { mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { sectionHead } from "@/composables/useSectionHead.svelte";
import { flush } from "@/ui/toast.svelte";
import Webhooks from "../webhooks/+page.svelte";
import Address from "../webhooks/[id]/+page.svelte";
import { settle } from "./answers";
import { button, changes, click, json, reads, reset, server } from "./backend";

vi.mock("$app/navigation", () => ({ beforeNavigate: () => {}, goto: vi.fn() }));
vi.mock("$app/state", () => ({ page: { params: { id: "w1" }, url: new URL("http://localhost/") } }));
vi.mock("@/utils/auth", async (original) => ({
  ...(await original<object>()),
  fetchWithAuth: (await import("./backend")).fetchWithAuth
}));

let page: ReturnType<typeof mount>;

const hook = (more: object = {}) => ({
  id: "w1",
  url: "https://crm.example.com/hook",
  events: ["document.completed"],
  enabled: true,
  secret_set: true,
  ...more
});
const line = {
  id: "d1",
  event_id: "doc1:3",
  event_type: "document.completed",
  state: "pending",
  tries: 1,
  tried: true,
  status: 500,
  created_at: "2027-01-01T10:00:00Z"
};
const full = (attempt: object) => ({
  ...line,
  payload: '{"type":"document.completed"}',
  attempts: [{ at: "2027-01-01T10:00:00Z", status: 500, ...attempt }]
});

/** Answers by the address: the webhook, its log, one delivery */
function serve(webhook: object, attempt: object = { response: "database is locked" }): void {
  server.answer = ({ method, url }) => {
    if (method !== "GET") return json({ data: {} });
    if (url.includes("/deliveries/")) return json({ data: full(attempt) });
    if (url.includes("/deliveries")) return json({ data: { items: [line], next_cursor: "" } });
    return json({ data: url.endsWith("/w1") ? webhook : { items: [webhook], next_cursor: "" } });
  };
}

async function open(component: typeof Address | typeof Webhooks): Promise<void> {
  page = mount(component, { target: document.body });
  await settle();
  await settle();
}

beforeEach(() => vi.spyOn(console, "error").mockImplementation(() => {}));

afterEach(async () => {
  await flush();
  unmount(page);
  vi.restoreAllMocks();
  reset();
});

it("tells in the list why Firmisto has switched an address off, and leads to its log", async () => {
  serve(hook({ enabled: false, disabled_reason: "gone" }));
  await open(Webhooks);

  expect(document.body.textContent).toContain("Firmisto switched it off: the address answered 410.");
  expect(document.querySelector('a[href="/settings/webhooks/w1"]')?.textContent?.trim()).toBe("Log");
});

it("shows what the address answered and what was sent", async () => {
  serve(hook());
  await open(Address);
  expect(reads).toContain("/v1/settings/webhooks/w1/deliveries?limit=20");
  expect(document.body.textContent).toContain("Waiting for a retry, 1 of 10");

  await click("Everybody signed");

  expect(document.body.textContent).toContain("database is locked");
  expect(document.querySelector("pre:last-of-type")?.textContent).toContain('"type": "document.completed"');
});

it("says why there is no answer of the address", async () => {
  serve(hook(), { response_not_kept: true });
  await open(Address);
  await click("Everybody signed");

  expect(document.body.textContent).toContain("Firmisto does not keep the answers");
});

it("sends a delivery again", async () => {
  serve(hook());
  await open(Address);
  await click("Everybody signed");
  await click("Send again now");

  expect(changes).toEqual([{ method: "POST", url: "/v1/settings/webhooks/w1/deliveries/d1/replay", body: undefined }]);
});

it("sends nothing to an address that is off, and says why it is off", async () => {
  serve(hook({ enabled: false, disabled_reason: "failing" }));
  await open(Address);

  expect(sectionHead()?.title).toBe("Address switched off");
  expect(document.body.textContent).toContain("Nothing got through in 75 hours.");
  expect(button("Resend failed").disabled).toBe(true);
});
