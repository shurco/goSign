import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { handToSignIn, takeSignIn } from "@/components/auth/handoff";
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

const field = (name: string) => document.querySelector<HTMLInputElement>(`input[name="${name}"]`)!;

function fill(name: string, value: string): void {
  field(name).value = value;
  field(name).dispatchEvent(new Event("input", { bubbles: true }));
}

/** Everything that the sign-up form asks for, but the address: an invitation brings it. */
function fillSignUp(): void {
  fill("first-name", "Ann");
  fill("last-name", "Lee");
  fill("password", "SecureP@ss1");
  fill("confirm-password", "SecureP@ss1");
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
  takeSignIn(); // nothing is left for the next test
  vi.unstubAllGlobals();
});

describe("sign-in", () => {
  const pair = { access_token: "a", refresh_token: "r" };

  it("goes back to the invitation, also after the code of two-factor sign-in", async () => {
    page = mount(SignIn, { target: document.body });
    expect(field("email").value).toBe("new@example.com");
    fill("password", "SecureP@ss1");
    answer = { requires_2fa: true };
    await submit();
    expect(goto).not.toHaveBeenCalled();
    answer = pair;
    fill("code", "123 456"); // the way the app shows it, pasted
    await submit();

    expect(sent[1]).toMatchObject({ password: "SecureP@ss1", code: "123456" });
    expect(goto).toHaveBeenCalledExactlyOnceWith("/invite");
  });

  it.each([
    ["?redirect=%2Ftemplates", true, "/templates"],
    ["?redirect=%2F%2Fx.test", false, "/dashboard"],
    ["", false, "/dashboard"]
  ])("with the query %j and an invitation %j goes to %s", async (search, invited, want) => {
    query = search;
    if (!invited) {
      store.clear();
    }
    answer = pair;
    page = mount(SignIn, { target: document.body });
    fill("email", "ann@example.com");
    fill("password", "SecureP@ss1");
    await submit();

    expect(goto).toHaveBeenCalledExactlyOnceWith(want);
  });

  it("tells when to try again after too many wrong passwords", async () => {
    vi.stubGlobal(
      "fetch",
      async () => new Response(JSON.stringify({ message: "Wait." }), { status: 429, headers: { "Retry-After": "900" } })
    );
    page = mount(SignIn, { target: document.body });
    fill("password", "SecureP@ss1");
    await submit();

    expect(document.querySelector('[role="alert"]')?.textContent).toBe("Too many requests. Try again in 15 min.");
    expect(goto).not.toHaveBeenCalled();
  });
});

describe("after the sign-up", () => {
  const unverified = () => new Response(JSON.stringify({ code: "email_not_verified" }), { status: 400 });

  beforeEach(() => {
    vi.useFakeTimers({ toFake: ["setInterval", "clearInterval"] });
    vi.stubGlobal("fetch", async (_url: string, options: RequestInit) => {
      sent.push(JSON.parse(String(options.body)));
      return unverified();
    });
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  const resend = () =>
    [...document.querySelectorAll("button")].find((button) => /send again|again in/i.test(button.textContent ?? ""))!;

  async function settle(): Promise<void> {
    await new Promise((resolve) => setTimeout(resolve));
    flushSync();
  }

  it("tells to check the email and repeats the sign-in only after a minute", async () => {
    handToSignIn({ email: "ann@example.com", password: "SecureP@ss1", note: "" });
    page = mount(SignIn, { target: document.body });
    await settle();

    expect(document.querySelector("h1")?.textContent).toBe("Check your email");
    expect(document.body.textContent).toContain("ann@example.com");
    expect(resend().disabled).toBe(true);
    expect(resend().textContent?.trim()).toBe("Again in 60 s");

    vi.advanceTimersByTime(60_000);
    flushSync();
    resend().click();
    await settle();

    expect(sent).toEqual([
      { email: "ann@example.com", password: "SecureP@ss1" },
      { email: "ann@example.com", password: "SecureP@ss1" }
    ]);
    expect(resend().disabled).toBe(true);
  });

  it("shows the form after a reload: the password was only in memory", async () => {
    handToSignIn({ email: "ann@example.com", password: "SecureP@ss1", note: "" });
    takeSignIn(); // a reload forgets it
    page = mount(SignIn, { target: document.body });
    await settle();

    expect(field("password").value).toBe("");
    expect(sent).toEqual([]);
  });

  it("does not say that a link was sent when the server has sent none", async () => {
    vi.stubGlobal(
      "fetch",
      async () => new Response(JSON.stringify({ code: "email_not_verified", data: { sent: false } }), { status: 400 })
    );
    handToSignIn({ email: "ann@example.com", password: "SecureP@ss1", note: "" });
    page = mount(SignIn, { target: document.body });
    await settle();

    expect(document.querySelector("h1")?.textContent).toBe("Email not verified");
    expect(document.body.textContent).toContain("a new email to ann@example.com was not sent");
    expect(document.body.textContent).not.toContain("We have sent a link");
  });

  it("tells that the address is not verified to who signs in", async () => {
    page = mount(SignIn, { target: document.body });
    fill("password", "SecureP@ss1");
    await submit();

    expect(document.querySelector("h1")?.textContent).toBe("Email not verified");
  });
});

describe("sign-up", () => {
  it("shows that an accepted invitation has made the account ready", async () => {
    answer = { user_id: "1", invitation: "accepted" };
    page = mount(SignUp, { target: document.body });
    fillSignUp();
    await submit();

    expect(sent[0]).toMatchObject({ email: "new@example.com", invitation_token: "abc" });
    expect(document.body.textContent).toContain("You are in the organization now");
    expect(openInvitation()).toBeNull();
    expect(goto).not.toHaveBeenCalled();
  });

  it.each([
    ["invitation_email_mismatch", "The invitation is for new@example.com and stays open", true],
    ["invitation_invalid", "This invitation does not work any more", false]
  ])("hands the sign-in page what has become of %s", async (invitation, text, remembered) => {
    answer = { user_id: "1", invitation };
    let handoff: ReturnType<typeof takeSignIn> = null;
    goto.mockImplementation(() => {
      handoff = takeSignIn(); // the sign-in page takes it when it mounts
    });
    page = mount(SignUp, { target: document.body });
    expect(field("email").value).toBe("new@example.com");
    fillSignUp();
    await submit();

    expect(sent).toHaveLength(1);
    expect(sent[0]).toMatchObject({ email: "new@example.com", invitation_token: "abc" });
    expect(goto).toHaveBeenCalledExactlyOnceWith("/auth/signin");
    expect(handoff).toMatchObject({ email: "new@example.com", password: "SecureP@ss1" });
    expect(handoff!.note).toContain(text);
    expect(openInvitation() !== null).toBe(remembered);
  });

  it("keeps no password when the sign-in page never mounts", async () => {
    answer = { user_id: "1" };
    page = mount(SignUp, { target: document.body });
    fillSignUp();
    await submit();

    expect(goto).toHaveBeenCalledExactlyOnceWith("/auth/signin");
    expect(takeSignIn()).toBeNull();
  });

  it("sends no token without an invitation", async () => {
    store.clear();
    answer = { user_id: "1" };
    page = mount(SignUp, { target: document.body });
    fill("email", "ann@example.com");
    fillSignUp();
    await submit();

    expect(sent[0]).not.toHaveProperty("invitation_token");
  });
});
