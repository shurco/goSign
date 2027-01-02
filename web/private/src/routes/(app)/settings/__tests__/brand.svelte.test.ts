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

const branding = { name: "Studio", color: "#ffc93d", sender_name: "", reply_to: "", email_footer: "" };
const preview = (name: string) => document.querySelector<HTMLElement>(`[data-preview="${name}"]`)!;

let page: ReturnType<typeof mount>;

beforeEach(async () => {
  server.answer = () =>
    json({
      data: {
        branding: { ...branding },
        organization_name: "Acme Ltd",
        logo_file_id: "f1",
        logo: "data:image/png;base64,AA"
      }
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

it("shows the signing page and the email before they are saved", async () => {
  await type("company", "");
  await type("sender", "Mira at Studio");
  await type("reply", "mira@example.com");
  await type("footer", "See you");

  expect(preview("page").querySelector("img")?.getAttribute("alt")).toBe("Acme Ltd");
  expect(preview("email").textContent).toContain("From: Mira at Studio");
  expect(preview("email").textContent).toContain("Reply to: mira@example.com");
  expect(preview("email").textContent).toContain("See you");
  expect(changes).toEqual([]);
});

it("saves the values and leaves a logo that has not changed", async () => {
  await type("company", "New name");
  await submit();

  expect(changes).toEqual([
    { method: "PUT", url: "/v1/settings/branding", body: { branding: { ...branding, name: "New name" } } }
  ]);
});

it("takes the logo and the colour away", async () => {
  await click("Remove logo");
  await click("Use the Firmisto colours");
  await submit();

  expect(changes).toEqual([
    { method: "PUT", url: "/v1/settings/branding", body: { branding: { ...branding, color: "" } } },
    { method: "DELETE", url: "/v1/settings/branding/logo", body: undefined }
  ]);
});

it("refuses a file that cannot be a logo before it is sent", async () => {
  const input = document.querySelector<HTMLInputElement>('input[type="file"]')!;
  const svg = new File(["<svg/>"], "a.svg", { type: "image/svg+xml" });
  Object.defineProperty(input, "files", { value: [svg], configurable: true });
  input.dispatchEvent(new Event("change", { bubbles: true }));
  await settle();
  await submit();

  expect(changes.map((call) => call.url)).toEqual(["/v1/settings/branding"]);
});
