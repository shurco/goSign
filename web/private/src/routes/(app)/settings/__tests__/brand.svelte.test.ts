import { mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import Brand from "../brand/+page.svelte";
import { settle } from "./answers";
import { changes, click, json, reset, server, submit, type } from "./backend";

vi.mock("$app/navigation", () => ({ beforeNavigate: () => {}, goto: vi.fn() }));
vi.mock("@/utils/auth", async (original) => ({
  ...(await original<object>()),
  fetchWithAuth: (await import("./backend")).fetchWithAuth
}));

let page: ReturnType<typeof mount>;

beforeEach(async () => {
  server.answer = () =>
    json({
      data: { branding: { company_name: "Studio", logo_url: "data:image/png;base64,AA", primary_color: "#ffc93d" } }
    });
  page = mount(Brand, { target: document.body });
  await settle();
});

afterEach(() => {
  unmount(page);
  reset();
});

it("tells which colour the text has got", async () => {
  expect(document.body.textContent).toContain("The text stayed dark");
  await type("color", "#160a06");

  expect(document.body.textContent).toContain("The text turned white");
});

it("saves the name, the logo and the colour", async () => {
  await type("company", "New name");
  await click("Remove logo");
  await submit();

  expect(changes).toEqual([
    {
      method: "PUT",
      url: "/v1/settings/branding",
      body: { branding: { company_name: "New name", logo_url: "", primary_color: "#ffc93d" } }
    }
  ]);
});
