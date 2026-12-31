import { flushSync, mount, unmount, type Component } from "svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { rememberInvitation } from "@/utils/invitation";
import { OAUTH_STARTED } from "@/utils/oauth";
import Callback from "../callback/+page.svelte";
import ChangeEmail from "../change-email/+page.svelte";
import Reset from "../password/reset/+page.svelte";
import VerifyEmail from "../verify-email/+page.svelte";

const goto = vi.fn();
let store: Map<string, string>;
let sent: { url: string; method?: string; body: unknown }[];
let answer: () => Response;
let page: ReturnType<typeof mount>;

vi.mock("$app/navigation", () => ({ goto: (path: string) => goto(path) }));

const settle = async (): Promise<void> => {
  await new Promise((resolve) => setTimeout(resolve));
  flushSync();
};

async function open(Page: Component, fragment: string): Promise<void> {
  history.replaceState(null, "", `/auth/page${fragment}`);
  page = mount(Page, { target: document.body });
  await settle();
  expect(location.href).toMatch(/\/auth\/page$/); // no token stays in the address
}

const alertText = () => document.querySelector('[role="alert"]')?.textContent;
const buttons = () => [...document.querySelectorAll("button")].map((b) => b.textContent?.trim());

async function click(text: string): Promise<void> {
  [...document.querySelectorAll("button")].find((b) => b.textContent?.trim() === text)!.click();
  await settle();
}

beforeEach(() => {
  goto.mockReset();
  store = new Map();
  sent = [];
  answer = () => new Response("{}");
  vi.stubGlobal("localStorage", {
    getItem: (key: string) => store.get(key) ?? null,
    setItem: (key: string, value: string) => store.set(key, value),
    removeItem: (key: string) => store.delete(key)
  });
  vi.stubGlobal("fetch", async (url: string, options: RequestInit) => {
    sent.push({ url, method: options.method, body: JSON.parse(String(options.body)) });
    return answer();
  });
});

afterEach(() => {
  unmount(page);
  vi.unstubAllGlobals();
  history.replaceState(null, "", "/");
});

describe.each([
  ["/v1/auth/verify-email", VerifyEmail, "Verify the address", "Your email address is verified"],
  ["/v1/auth/change-email", ChangeEmail, "Use this address", "Your email address has changed"]
])("%s", (url, Page, action, done) => {
  it("uses the link only after a click", async () => {
    await open(Page, "#token=abc");
    expect(sent).toEqual([]); // so a mail scanner that opens the page changes nothing

    await click(action);
    expect(sent).toEqual([{ url, method: "POST", body: { token: "abc" } }]);
    expect(document.querySelector('[role="status"]')?.textContent).toContain(done);
    expect(buttons()).toEqual(["Sign In"]);
  });

  it("tells that a link without a token is not complete", async () => {
    await open(Page, "");

    expect(alertText()).toContain("This link is not complete");
    expect(buttons()).toEqual(["Sign In"]);
  });

  it.each([
    [400, "token_invalid", "This link does not work any more", false],
    [409, "email_taken", "Another account uses this address by now", false],
    [500, "internal", "The request has failed", true]
  ])("explains the answer %i %s", async (status, code, text, again) => {
    answer = () => new Response(JSON.stringify({ message: "x", code }), { status });
    await open(Page, "#token=abc");
    await click(action);

    expect(alertText()).toContain(text);
    expect(buttons()).toEqual([again ? action : "Sign In"]);
  });
});

describe("new password", () => {
  it("sends the token of the link", async () => {
    await open(Reset, "#token=abc");
    for (const name of ["password", "confirm-password"]) {
      const input = document.querySelector<HTMLInputElement>(`input[name="${name}"]`)!;
      input.value = "BrandNewP@ss1";
      input.dispatchEvent(new Event("input", { bubbles: true }));
    }
    document.querySelector("form")!.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
    await settle();

    expect(sent).toEqual([
      { url: "/v1/auth/password/reset", method: "POST", body: { token: "abc", new_password: "BrandNewP@ss1" } }
    ]);
  });

  it("tells that a link without a token is not complete", async () => {
    await open(Reset, "");

    expect(alertText()).toContain("This link is not complete");
    expect(document.querySelector("form")).toBeNull();
    expect(buttons()).toEqual(["Send a new link"]);
  });

  it("offers another link when this one does not work any more", async () => {
    answer = () => new Response(JSON.stringify({ code: "token_invalid" }), { status: 400 });
    await open(Reset, "#token=abc");
    for (const name of ["password", "confirm-password"]) {
      const input = document.querySelector<HTMLInputElement>(`input[name="${name}"]`)!;
      input.value = "BrandNewP@ss1";
      input.dispatchEvent(new Event("input", { bubbles: true }));
    }
    document.querySelector("form")!.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
    await settle();

    expect(alertText()).toContain("This link does not work any more");
    await click("Send a new link");
    expect(goto).toHaveBeenCalledExactlyOnceWith("/auth/password/forgot");
  });
});

describe("return from Google and GitHub", () => {
  const session = () => [store.get("access_token"), store.get("refresh_token")];

  beforeEach(() => {
    sessionStorage.setItem(OAUTH_STARTED, "1");
    store.set("access_token", "old access");
    store.set("refresh_token", "old refresh");
  });

  it.each([
    ["the dashboard", false, "/dashboard"],
    ["the open invitation", true, "/invite"]
  ])("stores the tokens and opens %s", async (_, invited, want) => {
    if (invited) {
      rememberInvitation({ token: "abc", email: "new@example.com" });
    }
    await open(Callback, "#access_token=a&refresh_token=r");

    expect(session()).toEqual(["a", "r"]);
    expect(goto).toHaveBeenCalledExactlyOnceWith(want);

    // The start of one sign-in does not let a second pair in.
    unmount(page);
    await open(Callback, "#access_token=b&refresh_token=s");
    expect(session()).toEqual(["a", "r"]);
    expect(goto).toHaveBeenCalledOnce();
  });

  it.each([
    ["a pair that this tab has not asked for", false, "#access_token=a&refresh_token=r"],
    ["half a pair", true, "#access_token=a"]
  ])("refuses %s and keeps the session", async (_, started, fragment) => {
    if (!started) {
      sessionStorage.removeItem(OAUTH_STARTED);
    }
    await open(Callback, fragment);

    expect(alertText()).toContain("The sign-in has failed");
    expect(buttons()).toEqual(["Sign In"]);
    expect(session()).toEqual(["old access", "old refresh"]);
    expect(goto).not.toHaveBeenCalled();
    expect(sessionStorage.getItem(OAUTH_STARTED)).toBeNull();
  });
});
