import { mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { setLocale } from "@/i18n/index.svelte";
import Documents from "../documents/+page.svelte";
import { settle } from "./answers";
import { changes, json, reset, server, submit, type } from "./backend";

vi.mock("@/utils/auth", async (original) => ({
  ...(await original<object>()),
  fetchWithAuth: (await import("./backend")).fetchWithAuth
}));
vi.mock("$app/navigation", () => ({ beforeNavigate: vi.fn(), goto: vi.fn() }));

let page: ReturnType<typeof mount>;

const input = (name: string) => document.querySelector<HTMLInputElement>(`[name="${name}"]`)!;

beforeEach(async () => {
  reset();
  setLocale("en");
  server.answer = ({ body }) => json({ data: body ?? { expire_days: 30, reminder_days: [3, 7] } });
  page = mount(Documents, { target: document.body });
  await settle();
});

afterEach(() => {
  unmount(page);
});

it("shows what new documents get and saves a change", async () => {
  expect(input("expire_days").value).toBe("30");
  expect(input("reminder_days").value).toBe("3, 7");

  await type("expire_days", "0");
  await type("reminder_days", "5 1");
  await submit();

  expect(changes).toEqual([
    {
      method: "PUT",
      url: expect.stringContaining("/settings/documents"),
      body: { expire_days: 0, reminder_days: [1, 5] }
    }
  ]);
  expect(input("reminder_days").value).toBe("1, 5");
});

it("sends nothing that is wrong", async () => {
  await type("expire_days", "400");
  await type("reminder_days", "soon");
  await submit();

  expect(changes).toEqual([]);
  expect(document.body.textContent).toContain("A whole number from 0 to 365");
  expect(document.body.textContent).toContain("Write days from 1 to 365");
});
