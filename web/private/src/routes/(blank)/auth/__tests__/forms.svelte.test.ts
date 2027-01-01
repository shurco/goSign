import { flushSync, mount, unmount, type Component } from "svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import Forgot from "../password/forgot/+page.svelte";
import Reset from "../password/reset/+page.svelte";
import SignIn from "../signin/+page.svelte";
import SignUp from "../signup/+page.svelte";

let requests: ReturnType<typeof vi.fn>;
let answer: () => Response;
let page: ReturnType<typeof mount>;

vi.mock("$app/state", () => ({ page: { url: new URL("https://app.example.com/auth/signin") } }));
vi.mock("$app/navigation", () => ({ goto: vi.fn() }));

const field = (name: string) => document.querySelector<HTMLInputElement>(`input[name="${name}"]`)!;
const text = (selector: string) => document.querySelector(selector)?.textContent?.trim();

function fill(name: string, value: string): void {
  field(name).value = value;
  field(name).dispatchEvent(new Event("input", { bubbles: true }));
}

async function settle(): Promise<void> {
  await new Promise((resolve) => setTimeout(resolve));
  flushSync();
}

async function submit(): Promise<void> {
  document.querySelector("form")!.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
  await settle();
}

function open(Page: Component): void {
  page = mount(Page, { target: document.body });
  flushSync();
}

beforeEach(() => {
  answer = () => new Response("{}");
  requests = vi.fn(async (_url: string) => answer());
  vi.stubGlobal("fetch", requests);
  vi.stubGlobal("localStorage", { getItem: () => null, setItem: vi.fn(), removeItem: vi.fn() });
  history.replaceState(null, "", "/auth/page#token=abc");
});

afterEach(() => {
  unmount(page);
  vi.unstubAllGlobals();
  history.replaceState(null, "", "/");
});

describe.each([
  ["sign-in", SignIn, "email"],
  ["sign-up", SignUp, "first-name"],
  ["forgotten password", Forgot, "email"],
  ["new password", Reset, "password"]
])("%s with empty fields", (_, Page, first) => {
  it("sends nothing and puts the focus on the first wrong field", async () => {
    open(Page);
    await submit();

    // The sign-in page asks how people sign in here, which sends nothing of the form
    expect(requests.mock.calls.filter(([url]) => url !== "/v1/auth/methods")).toEqual([]);
    expect(field(first).getAttribute("aria-invalid")).toBe("true");
    expect(document.activeElement).toBe(field(first));
  });
});

it("checks a field when it is left, not while it is typed", async () => {
  open(SignIn);
  fill("email", "ann@");
  flushSync();
  expect(field("email").getAttribute("aria-invalid")).toBeNull();

  field("email").dispatchEvent(new FocusEvent("blur"));
  flushSync();
  expect(field("email").getAttribute("aria-invalid")).toBe("true");
});

it.each([
  ["invalid_credentials", 400, "The email or the password is wrong."],
  ["email_not_configured", 503, "Email is not configured on the server. Contact the administrator."],
  ["internal", 500, "The request has failed. Please try again."]
])("tells about the refusal %s of the server", async (code, status, want) => {
  answer = () => new Response(JSON.stringify({ code, message: "raw" }), { status });
  open(SignIn);
  fill("email", "ann@example.com");
  fill("password", "SecureP@ss1");
  await submit();

  expect(text('[role="alert"]')).toBe(want);
});

it("tells the same about every address after a request for a new password", async () => {
  open(Forgot);
  fill("email", "nobody@example.com");
  await submit();

  expect(text("h1")).toBe("The email is on its way");
  expect(document.body.textContent).toContain("If there is an account for nobody@example.com");
});
