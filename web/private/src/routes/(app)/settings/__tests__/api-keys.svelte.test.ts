import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { flush, hold } from "@/ui/toast.svelte";
import ApiKeys from "../api-keys/+page.svelte";
import { settle } from "./answers";
import { button, changes, click, json, reads, reset, server, submit, type } from "./backend";

vi.mock("$app/navigation", () => ({ beforeNavigate: () => {}, goto: vi.fn() }));
vi.mock("@/utils/auth", async (original) => ({
  ...(await original<object>()),
  fetchWithAuth: (await import("./backend")).fetchWithAuth
}));

let page: ReturnType<typeof mount>;

async function open(...keys: object[]): Promise<void> {
  server.answer = () => json({ data: { items: keys, next_cursor: "" } });
  page = mount(ApiKeys, { target: document.body });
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

it("keeps a new key on the screen after the list is loaded again", async () => {
  await open();
  await click("Create API Key");
  await type("name", "CI");
  await type("expires", "2099-01-31");
  server.answer = ({ method }) =>
    json({
      data:
        method === "POST"
          ? { key: "gs_secret" }
          : { items: [{ id: "k1", name: "CI", enabled: true, role: "viewer", hint: "" }] }
    });
  await submit();

  expect(changes).toEqual([
    {
      method: "POST",
      url: "/v1/settings/api",
      body: { name: "CI", role: "viewer", expires_at: new Date(2099, 0, 31, 23, 59, 59).getTime() / 1000 }
    }
  ]);
  expect(reads).toHaveLength(2);
  expect(document.body.textContent).toContain("CI");
  expect(document.querySelector("code")?.textContent).toBe("gs_secret");
  expect(button("Create API Key").disabled).toBe(true);

  await click("Key saved");
  expect(document.body.textContent).not.toContain("gs_secret");
});

it("creates a key without an end", async () => {
  await open();
  await click("Create API Key");
  await type("name", "CI");
  await submit();

  expect(changes[0].body).toEqual({ name: "CI", role: "viewer" });
});

it("creates a key with the chosen access", async () => {
  await open();
  await click("Create API Key");
  await type("name", "Report");
  document.querySelector<HTMLInputElement>('input[type="radio"][value="member"]')!.click();
  flushSync();
  expect(document.body.textContent).toContain("Can also create, change and send documents and templates.");
  await submit();

  expect(changes[0].body).toEqual({ name: "Report", role: "member" });
});

it("shows the access and the end of a key, on every part of the list", async () => {
  server.answer = ({ url }) =>
    json({
      data: url.includes("cursor=")
        ? { items: [{ id: "k6", name: "Old", enabled: true, role: "admin", hint: "" }], next_cursor: "" }
        : { items: [{ id: "k5", name: "New", enabled: true, role: "viewer", hint: "a1B2" }], next_cursor: "more" }
    });
  page = mount(ApiKeys, { target: document.body });
  await settle();

  expect(reads).toEqual(["/v1/settings/api", "/v1/settings/api?cursor=more"]);
  expect(document.body.textContent).toContain("gs_live_…a1B2");
  expect(document.body.textContent).toContain("Viewer");
  expect(document.body.textContent).toContain("Admin");
  expect(document.body.textContent).toContain("Old");
});

it("does not take a day in the past", async () => {
  await open();
  await click("Create API Key");
  await type("name", "CI");
  await type("expires", "2020-01-01");
  await submit();

  expect(changes).toEqual([]);
  expect(document.body.textContent).toContain("Choose today or a later day.");
});

it("does not take a year of five digits for a key without an end", async () => {
  await open();
  await click("Create API Key");
  await type("name", "CI");
  await type("expires", "20266-12-25");
  await submit();

  expect(changes).toEqual([]);
  expect(document.body.textContent).toContain("Choose a year with four digits.");
});

it("shows the last use and that a key has expired", async () => {
  await open({
    id: "k2",
    name: "Old",
    enabled: true,
    last_used_at: "2020-01-02T10:00:00Z",
    expires_at: "2020-02-01T10:00:00Z"
  });

  expect(document.body.textContent).toContain("Expired");
  expect(document.body.textContent).toContain("Last used");
});

it("switches a key off and deletes it", async () => {
  await open({ id: "k3", name: "Site", enabled: true });
  document.querySelector<HTMLInputElement>('input[role="switch"]')!.click();
  await settle();
  await click("Delete");
  await flush();

  expect(changes).toEqual([
    { method: "PATCH", url: "/v1/settings/api/k3", body: { enabled: false } },
    { method: "DELETE", url: "/v1/settings/api/k3", body: undefined }
  ]);
});

it("deletes a key as soon as the tab is hidden, and loads the list again if refused", async () => {
  await open({ id: "k4", name: "Gone", enabled: true });
  server.answer = ({ method }) =>
    method === "DELETE" ? json({ message: "gone", code: "not_found" }, 404) : json({ data: { items: [] } });
  await click("Delete");

  hold("hidden", true);
  await settle();

  expect(changes).toEqual([{ method: "DELETE", url: "/v1/settings/api/k4", body: undefined }]);
  expect(reads).toHaveLength(2);
});
