import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { openInvitation, rememberInvitation } from "@/utils/invitation";
import SignIn from "../signin/+page.svelte";
import SignUp from "../signup/+page.svelte";

const goto = vi.fn();
let store: Map<string, string>;
let query: string;
let answer: object;
let sent: Record<string, unknown>[];
let page: Record<string, never>;

vi.mock("$app/state", () => ({
  page: {
    get url() {
      return new URL(`https://app.example.com/auth/signin${query}`);
    }
  }
}));
vi.mock("$app/navigation", () => ({ goto: (path: string) => goto(path) }));

const field = (id: string) => document.querySelector<HTMLInputElement>(`#${id}`)!;

function fill(id: string, value: string): void {
  field(id).value = value;
  field(id).dispatchEvent(new Event("input", { bubbles: true }));
}

async function submit(): Promise<void> {
  document.querySelector("form")!.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
  await new Promise((resolve) => setTimeout(resolve));
  flushSync();
}

beforeEach(() => {
  goto.mockReset();
  store = new Map();
  vi.stubGlobal("localStorage", {
    getItem: (key: string) => store.get(key) ?? null,
    setItem: (key: string, value: string) => store.set(key, value),
    removeItem: (key: string) => store.delete(key)
  });
  query = "";
  sent = [];
  vi.stubGlobal("fetch", async (_url: string, options: RequestInit) => {
    sent.push(JSON.parse(String(options.body)));
    return new Response(JSON.stringify({ message: "Server message.", data: answer }));
  });
  rememberInvitation({ token: "abc", email: "new@example.com" });
});

afterEach(() => {
  unmount(page);
  vi.unstubAllGlobals();
});

describe("sign-in", () => {
  const pair = { access_token: "a", refresh_token: "r" };

  it("goes back to the invitation, also after the code of two-factor sign-in", async () => {
    page = mount(SignIn, { target: document.body });
    expect(field("email-address").value).toBe("new@example.com");
    answer = { requires_2fa: true };
    await submit();
    expect(goto).not.toHaveBeenCalled();
    answer = pair;
    fill("code", "123456");
    await submit();

    expect(goto).toHaveBeenCalledExactlyOnceWith("/invite");
  });

  it.each([
    ["?redirect=%2Ftemplates", true, "/templates"],
    ["", false, "/dashboard"]
  ])("with the query %j and an invitation %j goes to %s", async (search, invited, want) => {
    query = search;
    if (!invited) {
      store.clear();
    }
    answer = pair;
    page = mount(SignIn, { target: document.body });
    await submit();

    expect(goto).toHaveBeenCalledExactlyOnceWith(want);
  });

  it("tells when to try again after too many wrong passwords", async () => {
    vi.stubGlobal(
      "fetch",
      async () => new Response(JSON.stringify({ message: "Wait." }), { status: 429, headers: { "Retry-After": "900" } })
    );
    page = mount(SignIn, { target: document.body });
    await submit();

    expect(document.querySelector('[role="alert"]')?.textContent).toBe("Too many requests. Try again in 15 min.");
    expect(goto).not.toHaveBeenCalled();
  });
});

describe("sign-up", () => {
  it.each([
    ["accepted", "You are in the organization now", false],
    ["invitation_email_mismatch", "The invitation is for new@example.com and stays open", true],
    ["invitation_invalid", "This invitation does not work any more", false]
  ])("sends the token and explains %s", async (invitation, text, remembered) => {
    answer = { user_id: "1", invitation };
    page = mount(SignUp, { target: document.body });
    expect(field("email-address").value).toBe("new@example.com");
    fill("password", "SecureP@ss1");
    fill("confirm-password", "SecureP@ss1");
    await submit();

    expect(sent).toHaveLength(1);
    expect(sent[0]).toMatchObject({ email: "new@example.com", invitation_token: "abc" });
    expect(document.body.textContent).toContain("Server message.");
    expect(document.body.textContent).toContain(text);
    expect(openInvitation() !== null).toBe(remembered);
  });

  it("sends no token without an invitation", async () => {
    store.clear();
    answer = { user_id: "1" };
    page = mount(SignUp, { target: document.body });
    fill("password", "SecureP@ss1");
    fill("confirm-password", "SecureP@ss1");
    await submit();

    expect(sent[0]).not.toHaveProperty("invitation_token");
  });
});
