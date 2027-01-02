import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

/** A token as the server makes it: only the claims matter here. */
const tokenOf = (user: string, id = "1", org = "home") =>
  `header.${btoa(JSON.stringify({ sub: user, org, jti: id }))}.signature`;

const claim = (authorization: string | null) => authorization && JSON.parse(atob(authorization.split(".")[1]));

const reload = vi.fn();
const navigate = vi.fn();
let auth: typeof import("../auth");
let store: Map<string, string>;
let sent: { url: string; user: string | null; body: unknown }[];
/** Resolves the oldest request that waits for an answer. */
let answers: ((response: Response) => void)[];

const tick = () => new Promise((resolve) => setTimeout(resolve));
const answer = async (status: number, data?: object) => {
  answers.shift()!(new Response(JSON.stringify({ data }), { status }));
  await tick();
};
const post = () => auth.fetchWithAuth("/v1/templates", { method: "POST", body: "{}" });
const urls = () => sent.map(({ url }) => url);
const signIn = (user: string) => auth.startSession(tokenOf(user));
/** Another tab writes the storage, and has its own token in memory. */
const otherTab = (identity: string | null) =>
  identity === null ? store.delete("firmisto_session") : store.set("firmisto_session", identity);

beforeEach(async () => {
  vi.resetModules();
  auth = await import("../auth");
  auth.setAuthNavigate(navigate);
  store = new Map();
  sent = [];
  answers = [];
  vi.stubGlobal("localStorage", {
    getItem: (key: string) => store.get(key) ?? null,
    setItem: (key: string, value: string) => store.set(key, value),
    removeItem: (key: string) => store.delete(key)
  });
  vi.stubGlobal("window", {
    location: { pathname: "/dashboard", search: "?group=mine", reload },
    dispatchEvent: vi.fn()
  });
  vi.stubGlobal("fetch", (url: string, options: RequestInit) => {
    sent.push({
      url,
      user: claim(new Headers(options.headers).get("Authorization"))?.sub ?? null,
      body: options.body ? JSON.parse(String(options.body)) : undefined
    });
    return url === "/v1/auth/signout"
      ? Promise.resolve(new Response("{}"))
      : new Promise((resolve) => answers.push(resolve));
  });
});

afterEach(() => {
  vi.unstubAllGlobals();
  reload.mockReset();
  navigate.mockReset();
});

it("keeps no token in the storage", () => {
  signIn("ann");

  expect([...store]).toEqual([["firmisto_session", "ann home"]]);
});

it("renews the session of the cookie before the first request of a new tab", async () => {
  otherTab("ann home");
  const first = post();
  await answer(200, { access_token: tokenOf("ann") });
  await answer(200);

  expect((await first).status).toBe(200);
  expect(urls()).toEqual(["/v1/auth/refresh", "/v1/templates"]);
  expect(sent[0].body).toBeUndefined(); // the cookie is the proof
});

it("sends nothing without a session", async () => {
  expect((await post()).status).toBe(401);
  expect(sent).toEqual([]);
});

it("repeats parallel requests with one refresh", async () => {
  signIn("ann");
  const [first, second] = [post(), post()];
  await answer(401);
  await answer(401);
  await answer(200, { access_token: tokenOf("ann", "2") });
  await answer(200);
  await answer(200);

  expect([(await first).status, (await second).status]).toEqual([200, 200]);
  expect(urls().filter((url) => url === "/v1/auth/refresh")).toHaveLength(1);
});

it("signs out when the session has ended, and comes back to the page", async () => {
  signIn("ann");
  const first = post();
  await answer(401);
  await answer(401);

  expect((await first).status).toBe(401);
  expect(store.size).toBe(0);
  expect(navigate).toHaveBeenCalledExactlyOnceWith("/auth/signin?redirect=%2Fdashboard%3Fgroup%3Dmine");
  expect(window.dispatchEvent).toHaveBeenCalledOnce(); // nobody keeps what they know about Ann
});

it("stays on a page that works without signing in when the session ends", async () => {
  Object.assign(window.location, { pathname: "/verify", search: "?document=7c1e" });
  signIn("ann");
  const first = post();
  await answer(401);
  await answer(401);

  expect((await first).status).toBe(401);
  expect(store.size).toBe(0);
  expect(navigate).not.toHaveBeenCalled();
});

it("keeps the session when the refresh fails for another reason", async () => {
  signIn("ann");
  const first = post();
  await answer(401);
  await answer(500);

  expect((await first).status).toBe(401);
  expect(store.size).toBe(1);
  expect(navigate).not.toHaveBeenCalled();
});

it("does not sign the user in again after a sign-out in another tab", async () => {
  signIn("ann");
  const first = post();
  await answer(401);
  otherTab(null);
  await answer(200, { access_token: tokenOf("ann", "2") });

  expect((await first).status).toBe(401);
  expect(store.size).toBe(0);
});

describe("Bob signs in in another tab while requests of Ann are on their way", () => {
  it("does not repeat a request as Bob", async () => {
    signIn("ann");
    const first = post();
    otherTab("bob home");
    await answer(401);
    await answer(200, { access_token: tokenOf("bob") }); // the cookie is the one of Bob

    expect((await first).status).toBe(401);
    expect(sent.filter(({ url }) => url === "/v1/templates")).toHaveLength(1);
    expect(reload).toHaveBeenCalledOnce();
    expect(store.get("firmisto_session")).toBe("bob home");
  });

  it("does not sign Bob out when the refresh of Ann is refused", async () => {
    signIn("ann");
    const first = post();
    await answer(401);
    otherTab("bob home");
    await answer(401);

    expect((await first).status).toBe(401);
    expect(store.get("firmisto_session")).toBe("bob home");
    expect(navigate).not.toHaveBeenCalled();
  });

  it("reloads instead of sending before the storage event arrives", async () => {
    signIn("ann");
    const first = post();
    await answer(200);
    await first;
    otherTab("bob home");

    expect((await post()).status).toBe(401);
    expect(sent).toHaveLength(1);
    expect(reload).toHaveBeenCalledOnce();
    // The tab is still the one of Ann, so the late event is noticed too.
    const event = new StorageEvent("storage", { key: "firmisto_session", newValue: "bob home" });
    expect(auth.sessionChanged(event)).toBe(true);
  });
});

it("lets Bob sign in in the same tab after Ann has signed out", async () => {
  signIn("ann");
  const first = post();
  await answer(200);
  await first;
  await auth.logout();
  signIn("bob");

  const second = post();
  await answer(200);

  expect((await second).status).toBe(200);
  expect(urls()).toEqual(["/v1/templates", "/v1/auth/signout", "/v1/templates"]);
  expect(sent.at(-1)?.user).toBe("bob");
  expect(reload).not.toHaveBeenCalled();
});

// The refresh of a removed member gives the personal organization, where the request does not belong.
it("reloads instead of repeating a request in another organization", async () => {
  signIn("ann");
  const first = post();
  await answer(401);
  await answer(200, { access_token: tokenOf("ann", "2", "other") });

  expect((await first).status).toBe(401);
  expect(sent.filter(({ url }) => url === "/v1/templates")).toHaveLength(1);
  expect(reload).toHaveBeenCalledOnce();
});

describe("switchOrganization", () => {
  const switched = { access_token: tokenOf("ann", "2", "acme") };

  beforeEach(() => signIn("ann"));

  it("takes the token of the organization and reloads the page", async () => {
    const result = auth.switchOrganization("acme");
    await answer(200, switched);

    expect(await result).toBe(true);
    expect(auth.sessionIds()).toEqual({ user: "ann", organization: "acme" });
    expect(reload).toHaveBeenCalledOnce();
  });

  it("leaves everything as it is when the server refuses", async () => {
    const result = auth.switchOrganization("acme");
    await answer(404);

    expect(await result).toBe(false);
    expect(auth.sessionIds().organization).toBe("home");
    expect(reload).not.toHaveBeenCalled();
  });

  it("works with an expired access token", async () => {
    const result = auth.switchOrganization("acme");
    await answer(401);
    await answer(200, { access_token: tokenOf("ann", "2") });
    await answer(200, switched);

    expect(await result).toBe(true);
  });

  it.each([
    ["Bob signs in", "bob home"],
    ["the user signs out", null]
  ])("does not take the token when %s meanwhile", async (_, identity) => {
    const result = auth.switchOrganization("acme");
    otherTab(identity);
    await answer(200, switched);

    expect(await result).toBe(false);
    expect(store.get("firmisto_session") ?? null).toBe(identity);
    expect(reload).not.toHaveBeenCalled();
  });
});

describe("acceptInvitation", () => {
  beforeEach(() => signIn("ann"));

  it("takes the token of the new organization", async () => {
    const result = auth.acceptInvitation("abc");
    await answer(200, {
      access_token: tokenOf("ann", "2", "acme"),
      organization_id: "acme",
      already_member: true
    });

    expect(await result).toEqual({ joined: true, opened: true, alreadyMember: true });
    expect(sent[0].body).toEqual({ token: "abc" });
    expect(auth.sessionIds().organization).toBe("acme");
  });

  it("tells why the server refuses", async () => {
    const result = auth.acceptInvitation("abc");
    answers.shift()!(new Response(JSON.stringify({ code: "invitation_invalid" }), { status: 404 }));

    expect(await result).toEqual({ joined: false, code: "invitation_invalid" });
  });

  it("tells that the person is a member when the server has made no token", async () => {
    const result = auth.acceptInvitation("abc");
    await answer(200, { organization_id: "acme", already_member: false });

    expect(await result).toEqual({ joined: true, opened: false, alreadyMember: false });
    expect(auth.sessionIds().organization).toBe("home");
  });
});

describe("sessionChanged", () => {
  const event = (key: string, newValue: string | null) => new StorageEvent("storage", { key, newValue });

  beforeEach(async () => {
    signIn("ann");
    const first = post();
    await answer(200);
    await first; // the tab now shows data of ann
  });

  it.each([
    ["another user signs in", "firmisto_session", "bob home", true],
    ["the user signs out", "firmisto_session", null, true],
    ["the user switches the organization", "firmisto_session", "ann acme", true],
    ["the session is renewed", "firmisto_session", "ann home", false],
    ["something else changes", "locale", "ru", false]
  ])("%s", (_, key, value, want) => {
    expect(auth.sessionChanged(event(key, value))).toBe(want);
  });
});

// A signer has no account: their page must not lose what they have typed.
it("sessionChanged ignores a tab that has sent nothing as a user", () => {
  const event = new StorageEvent("storage", { key: "firmisto_session", newValue: "bob home" });

  expect(auth.sessionChanged(event)).toBe(false);
});

// A shared computer: who is told that they have left must have left.
it("keeps the session when the server did not sign out", async () => {
  signIn("ann");
  vi.stubGlobal("fetch", () => Promise.reject(new TypeError("offline")));

  await auth.logout();

  expect(auth.signedIn()).toBe(true);
  expect(navigate).not.toHaveBeenCalled();
});

it("renews under a lock that the tabs share", async () => {
  const request = vi.fn((_name: string, run: () => Promise<string | null>) => run());
  vi.stubGlobal("navigator", { locks: { request } });
  otherTab("ann home");

  const first = post();
  await answer(200, { access_token: tokenOf("ann") });
  await answer(200);

  expect((await first).status).toBe(200);
  expect(request).toHaveBeenCalledExactlyOnceWith("firmisto_refresh", expect.any(Function));
});
