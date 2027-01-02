import { flushSync } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { setLocale } from "@/i18n/index.svelte";
import * as router from "./history.svelte";
import { field, form } from "./form";
import { button, close, open, tap } from "./page";

vi.mock("$app/navigation", () => import("./history.svelte"));
vi.mock("$app/state", async () => ({ page: (await import("./history.svelte")).screen }));

const data = {
  state: "sent",
  title: "Agreement",
  sender: { name: "Ann Lee", organization: "Studio" },
  me: { state: "invited", role_id: "r1", name: "Mira", email: "mira@example.test" },
  form: form(field("city"))
};

const requests: string[] = [];

function serve(brand?: object): void {
  vi.stubGlobal("fetch", (url: string) => {
    requests.push(url);
    if (url.endsWith("/logo")) {
      // A Blob of jsdom is not a body for the Response of Node, which would turn it into text
      return Promise.resolve(new Response("png", { headers: { "Content-Type": "image/png" } }));
    }
    return Promise.resolve(new Response(JSON.stringify({ success: true, data: { ...data, brand } })));
  });
}

beforeEach(() => {
  vi.useFakeTimers();
  router.reset();
  requests.length = 0;
});

afterEach(() => {
  close();
  vi.unstubAllGlobals();
  vi.useRealTimers();
  setLocale("en");
});

const header = () => document.querySelector(".band.screen header")!;
const portal = () => document.querySelector<HTMLElement>(".portal")!;

it("shows the logo, the name and the colour of the organization", async () => {
  serve({ name: "Studio Brand", color: "#ffc93d", text_color: "#000000", logo: "/v1/sign/secret/logo" });
  await open();
  await vi.waitFor(() => expect(header().querySelector("img")).not.toBeNull());
  flushSync();

  expect(header().textContent).toContain("Studio Brand");
  expect(header().querySelector("img")!.src).toMatch(/^data:image\/png/);
  expect(portal().hasAttribute("data-branded")).toBe(true);
  expect(portal().style.getPropertyValue("--brand")).toBe("#ffc93d");
  expect(portal().style.getPropertyValue("--brand-text")).toBe("#000000");
  // The sender is still named where the page says who asks
  expect(document.querySelector("main")!.textContent).toContain("Ann Lee");
  expect(document.querySelector("main")!.textContent).toContain("Signed via Firmisto");

  await tap("Start");
  expect(button("Next")).toBeDefined();
  expect(header().querySelector("img")).not.toBeNull();
  expect(requests.filter((url) => url.endsWith("/logo"))).toEqual(["/v1/sign/secret/logo"]);
});

it("keeps the colours of Firmisto without a colour of its own, and asks for no logo without one", async () => {
  serve({ name: "Studio" });
  await open();

  expect(portal().hasAttribute("data-branded")).toBe(false);
  expect(header().querySelector("img")).toBeNull();
  expect(requests.some((url) => url.endsWith("/logo"))).toBe(false);
});
