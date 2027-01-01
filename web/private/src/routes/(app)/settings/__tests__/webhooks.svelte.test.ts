import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { flush, hold, undo } from "@/ui/toast.svelte";
import Webhooks from "../webhooks/+page.svelte";
import { settle } from "./answers";
import { button, changes, click, json, reads, reset, server, submit, type } from "./backend";

vi.mock("$app/navigation", () => ({ beforeNavigate: () => {}, goto: vi.fn() }));
vi.mock("@/utils/auth", async (original) => ({
  ...(await original<object>()),
  fetchWithAuth: (await import("./backend")).fetchWithAuth
}));

let page: ReturnType<typeof mount>;
const hook = (id: string) => ({
  id,
  url: `https://example.com/${id}`,
  events: ["document.completed"],
  enabled: true,
  secret_set: true
});

async function open(...items: object[]): Promise<void> {
  server.answer = () => json({ data: { items } });
  page = mount(Webhooks, { target: document.body });
  await settle();
}

beforeEach(() => vi.spyOn(console, "error").mockImplementation(() => {}));

afterEach(async () => {
  await flush();
  hold("hidden", false);
  unmount(page);
  vi.restoreAllMocks();
  reset();
});

it("tells why the list is not there", async () => {
  server.answer = () => json({ message: "no", code: "forbidden" }, 403);
  page = mount(Webhooks, { target: document.body });
  await settle();

  expect(document.querySelector('[role="alert"]')?.textContent).toContain("You do not have permission");
  expect(document.body.textContent).not.toContain("No addresses yet.");
});

it("shows the events by name and that a secret is saved", async () => {
  await open(hook("w1"));

  expect(document.body.textContent).toContain("Everybody signed · secret saved");
});

it("saves a change of a webhook and keeps its secret", async () => {
  await open(hook("w2"));
  await click("Edit");
  await type("url", "https://example.com/new");
  await submit();

  expect(changes).toEqual([
    {
      method: "PUT",
      url: "/v1/settings/webhooks/w2",
      body: { url: "https://example.com/new", events: ["document.completed"], secret: "", enabled: true }
    }
  ]);
});

it("switches a webhook off, and back if the server refuses", async () => {
  await open(hook("w3"));
  server.answer = () => json({ message: "forbidden address", code: "webhook_url_forbidden" }, 400);
  const toggle = document.querySelector<HTMLInputElement>('input[role="switch"]')!;
  toggle.click();
  await settle();

  // Without a secret in the request the server keeps the saved one
  expect(changes[0].body).toEqual({ url: "https://example.com/w3", events: ["document.completed"], enabled: false });
  expect(toggle.checked).toBe(true);
});

it("asks for an event before it sends", async () => {
  await open();
  await click("Add Webhook");
  await type("url", "https://example.com/hook");
  document.querySelector<HTMLInputElement>("fieldset input:checked")!.click();
  await submit();

  expect(changes).toEqual([]);
  expect(document.body.textContent).toContain("Choose at least one event.");
});

it("leaves the address to the server", async () => {
  await open();
  await click("Add Webhook");
  await type("url", "http://10.0.0.5/hook");
  server.answer = () => json({ message: "forbidden address", code: "webhook_url_forbidden" }, 400);
  await submit();

  expect(document.querySelector('[role="alert"]')?.textContent).toContain("This address is not allowed.");
});

it("shows the secret that the server has made until it is saved", async () => {
  await open();
  await click("Add Webhook");
  await type("url", "https://example.com/hook");
  server.answer = ({ method }) => json({ data: method === "POST" ? { secret: "made" } : { items: [] } });
  await submit();

  expect(document.querySelector("code")?.textContent).toBe("made");
  expect(button("Add Webhook").disabled).toBe(true);
  await click("Secret saved");
  expect(document.body.textContent).not.toContain("made");
});

it("does not show a secret that the person has chosen", async () => {
  await open();
  await click("Add Webhook");
  await type("url", "https://example.com/hook");
  await type("secret", "mine");
  server.answer = ({ method }) => json({ data: method === "POST" ? { secret: "mine" } : { items: [] } });
  await submit();

  expect(changes[0].body).toMatchObject({ secret: "mine" });
  expect(document.querySelector("code")).toBeNull();
});

it("keeps a new secret on the screen when another webhook is saved", async () => {
  await open(hook("w6"));
  await click("Add Webhook");
  await type("url", "https://example.com/hook");
  server.answer = ({ method }) => json({ data: method === "POST" ? { secret: "whsec_1" } : { items: [hook("w6")] } });
  await submit();
  await click("Edit");
  await submit();

  expect(changes.map(({ method }) => method)).toEqual(["POST", "PUT"]);
  expect(document.querySelector("code")?.textContent).toBe("whsec_1");
});

it("cannot be cancelled while it is being saved", async () => {
  await open(hook("w7"));
  await click("Edit");
  document.querySelector("form")!.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
  flushSync();

  expect(button("Cancel").disabled).toBe(true);
  await settle();
});

it("deletes a webhook after the time to undo it", async () => {
  await open(hook("w4"));
  await click("Delete");
  expect(document.body.textContent).not.toContain("https://example.com/w4");
  undo();
  await settle();
  expect(document.body.textContent).toContain("https://example.com/w4");

  await click("Delete");
  await flush();
  expect(changes).toEqual([{ method: "DELETE", url: "/v1/settings/webhooks/w4", body: undefined }]);
});

it("deletes a webhook as soon as the tab is hidden, and loads the list again if refused", async () => {
  await open(hook("w5"));
  server.answer = ({ method }) =>
    method === "DELETE" ? json({ message: "gone", code: "not_found" }, 404) : json({ data: { items: [] } });
  await click("Delete");

  hold("hidden", true);
  await settle();

  expect(changes).toEqual([{ method: "DELETE", url: "/v1/settings/webhooks/w5", body: undefined }]);
  // The list is read again. Each webhook of a list has also its deliveries read, for its line.
  expect(reads.filter((url) => url === "/v1/settings/webhooks")).toHaveLength(2);
});
