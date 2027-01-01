import { mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { setLocale } from "@/i18n/index.svelte";
import { flush, undo } from "@/ui/toast.svelte";
import Embed from "../embed/+page.svelte";
import { settle } from "./answers";
import { changes, json, reset, server, submit, type } from "./backend";

vi.mock("@/utils/auth", async (original) => ({
  ...(await original<object>()),
  fetchWithAuth: (await import("./backend")).fetchWithAuth
}));
vi.mock("$app/navigation", () => ({ beforeNavigate: vi.fn(), goto: vi.fn() }));

const FIRST = "https://app.example.com";
const SECOND = "http://localhost:3000";

let page: ReturnType<typeof mount>;
let stored: string[];

const listed = () => [...document.querySelectorAll("li b")].map((b) => b.textContent);
const shown = () => document.body.textContent ?? "";
const sent = () => changes.map((call) => call.body.origins);

async function open(origins: string[]): Promise<void> {
  stored = origins;
  page = mount(Embed, { target: document.body });
  await settle();
}

async function add(address: string): Promise<void> {
  await type("origin", address);
  await submit();
}

async function remove(origin: string): Promise<void> {
  document.querySelector<HTMLButtonElement>(`[aria-label="Delete: ${origin}"]`)!.click();
  await settle();
}

beforeEach(() => {
  reset();
  setLocale("en");
  server.answer = ({ body }) => {
    stored = body?.origins ?? stored;
    return json({ data: { origins: stored } });
  };
});

afterEach(async () => {
  await flush();
  unmount(page);
});

it("lists the addresses and adds one without the trailing slash", async () => {
  await open([FIRST]);

  await add(` ${SECOND}/ `);

  expect(sent()).toEqual([[FIRST, SECOND]]);
  expect(listed()).toEqual([FIRST, SECOND]);
  expect(document.querySelector<HTMLInputElement>('[name="origin"]')!.value).toBe("");
});

it("says that an empty list allows nothing, and shows the code anyway", async () => {
  await open([]);

  expect(shown()).toContain("Embedding is not allowed");
  expect(document.querySelector("pre")!.textContent).toContain(`<script src="${location.origin}/embed.js"></script>`);
});

it("explains under the field why the server has refused an address", async () => {
  await open([]);
  server.answer = ({ body }) => json({ code: "validation_failed", data: { origin: body.origins.at(-1) } }, 400);

  await add("https://crm.example.com/sign");

  expect(shown()).toContain("Remove the path");
  expect(listed()).toEqual([]);
});

it("takes an address back before anything is sent", async () => {
  await open([FIRST, SECOND]);

  await remove(FIRST);
  expect(listed()).toEqual([SECOND]);
  undo();
  await settle();

  expect(listed()).toEqual([FIRST, SECOND]);
  expect(changes).toEqual([]);
});

it("removes an address once the time for undo is over, before it adds another", async () => {
  await open([FIRST]);

  await remove(FIRST);
  await add(SECOND);

  expect(sent()).toEqual([[], [SECOND]]);
  expect(listed()).toEqual([SECOND]);
});

it("puts the address back if the server refuses the removal", async () => {
  vi.spyOn(console, "error").mockImplementation(() => {});
  await open([FIRST]);
  server.answer = () => json({ code: "internal" }, 500);

  await remove(FIRST);
  await flush();
  await settle();

  expect(listed()).toEqual([FIRST]);
});

it("sends no more than 20 addresses", async () => {
  await open(Array.from({ length: 20 }, (_, i) => `https://site${i}.example.com`));

  await add(FIRST);

  expect(changes).toEqual([]);
  expect(shown()).toContain("No more than 20 addresses");
});
