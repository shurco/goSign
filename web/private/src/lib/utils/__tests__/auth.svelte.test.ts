import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { fetchWithAuth, sessionChanged, setAuthNavigate } from "../auth";

/** A token as the server makes it: only the claims matter here. */
const tokenOf = (user: string, id = "1", org = "home") =>
  `header.${btoa(JSON.stringify({ sub: user, org, jti: id }))}.signature`;

// Another tab has used the shared refresh token first: the server refuses it here.
describe("refresh refused with 401", () => {
  const navigate = vi.fn();
  let store: Map<string, string>;

  const storeNewPair = () => {
    store.set("access_token", "new access");
    store.set("refresh_token", "new refresh");
  };

  beforeEach(() => {
    vi.useFakeTimers();
    setAuthNavigate(navigate);
    store = new Map([
      ["access_token", "expired access"],
      ["refresh_token", "used refresh"]
    ]);
    vi.stubGlobal("localStorage", {
      getItem: (key: string) => store.get(key) ?? null,
      setItem: (key: string, value: string) => store.set(key, value),
      removeItem: (key: string) => store.delete(key)
    });
    vi.stubGlobal("fetch", async (url: string, options: RequestInit) => {
      const isValid =
        url !== "/v1/auth/refresh" && new Headers(options.headers).get("Authorization") === "Bearer new access";
      return new Response("{}", { status: isValid ? 200 : 401 });
    });
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
    navigate.mockReset();
  });

  /** Starts a request and returns a function that reads its status, null while it is pending. */
  function request(): () => number | null {
    let status: number | null = null;
    void fetchWithAuth("/v1/templates").then((response) => (status = response.status));
    return () => status;
  }

  it("uses the pair another tab has already stored", async () => {
    const refused = globalThis.fetch;
    vi.stubGlobal("fetch", (url: string, options: RequestInit) => {
      if (url === "/v1/auth/refresh") {
        storeNewPair();
      }
      return refused(url, options);
    });

    const status = request();
    await vi.advanceTimersByTimeAsync(0);

    expect(status()).toBe(200);
    expect(navigate).not.toHaveBeenCalled();
  });

  it("waits for a pair another tab stores 200 ms later", async () => {
    setTimeout(storeNewPair, 200);

    const status = request();
    await vi.advanceTimersByTimeAsync(150);
    expect(status()).toBeNull();
    await vi.advanceTimersByTimeAsync(150);

    expect(status()).toBe(200);
    expect(store.get("refresh_token")).toBe("new refresh");
    expect(navigate).not.toHaveBeenCalled();
  });

  it("stays on a page that works without signing in when the session ends", async () => {
    history.replaceState(null, "", "/verify?document=7c1e");

    request();
    await vi.advanceTimersByTimeAsync(2000);
    history.replaceState(null, "", "/");

    expect(store.has("access_token")).toBe(false);
    expect(navigate).not.toHaveBeenCalled();
  });

  it("signs out after a second when nobody stores a new pair", async () => {
    const status = request();
    await vi.advanceTimersByTimeAsync(900);
    expect(navigate).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(200);

    expect(status()).toBe(401);
    expect(store.size).toBe(0);
    expect(navigate).toHaveBeenCalledExactlyOnceWith("/auth/signin?redirect=%2F");
  });

  it("signs out at once when another tab signs out", async () => {
    setTimeout(() => store.clear(), 200);

    const status = request();
    await vi.advanceTimersByTimeAsync(150);
    expect(navigate).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(150);

    expect(status()).toBe(401);
    expect(navigate).toHaveBeenCalledExactlyOnceWith("/auth/signin?redirect=%2F");
  });

  it("leaves the pair of another user alone and does not repeat the request", async () => {
    store.set("refresh_token", tokenOf("ann"));
    const requests = vi.fn(globalThis.fetch);
    vi.stubGlobal("fetch", requests);
    setTimeout(() => {
      store.set("access_token", tokenOf("bob"));
      store.set("refresh_token", tokenOf("bob", "2"));
    }, 200);

    const status = request();
    await vi.advanceTimersByTimeAsync(300);

    expect(status()).toBe(401);
    expect(requests.mock.calls.map(([url]) => url)).toEqual(["/v1/templates", "/v1/auth/refresh"]);
    expect(store.get("refresh_token")).toBe(tokenOf("bob", "2"));
    expect(navigate).not.toHaveBeenCalled();
  });
});

// The session in this browser has changed while the server was answering the refresh.
describe("refresh answered with 200", () => {
  let store: Map<string, string>;
  let sent: { url: string; token?: string; authorization: string | null }[];
  let whileRefreshing: () => void;

  beforeEach(() => {
    store = new Map([
      ["access_token", tokenOf("ann", "expired")],
      ["refresh_token", tokenOf("ann", "sent")]
    ]);
    sent = [];
    whileRefreshing = () => {};
    vi.stubGlobal("localStorage", {
      getItem: (key: string) => store.get(key) ?? null,
      setItem: (key: string, value: string) => store.set(key, value),
      removeItem: (key: string) => store.delete(key)
    });
    vi.stubGlobal("fetch", async (url: string, options: RequestInit) => {
      const authorization = new Headers(options.headers).get("Authorization");
      sent.push({
        url,
        authorization,
        token: options.body ? JSON.parse(String(options.body)).refresh_token : undefined
      });
      if (url === "/v1/auth/refresh") {
        whileRefreshing();
        const data = { access_token: tokenOf("ann", "fresh access"), refresh_token: tokenOf("ann", "fresh refresh") };
        return new Response(JSON.stringify({ data }));
      }
      return new Response("{}", { status: authorization === `Bearer ${tokenOf("ann", "expired")}` ? 401 : 200 });
    });
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  const revoked = () => sent.filter(({ url }) => url === "/v1/auth/signout").map(({ token }) => token);

  it("stores the new pair", async () => {
    const response = await fetchWithAuth("/v1/templates");

    expect(response.status).toBe(200);
    expect(store.get("refresh_token")).toBe(tokenOf("ann", "fresh refresh"));
    expect(revoked()).toEqual([]);
  });

  it("does not sign the user in again after a sign-out", async () => {
    whileRefreshing = () => store.clear();

    const response = await fetchWithAuth("/v1/templates");

    expect(response.status).toBe(401);
    expect(store.size).toBe(0);
    expect(revoked()).toEqual([tokenOf("ann", "fresh refresh")]);
  });

  it("goes on with the pair the same user got in another tab", async () => {
    whileRefreshing = () => {
      store.set("access_token", tokenOf("ann", "other tab"));
      store.set("refresh_token", tokenOf("ann", "other tab"));
    };

    const response = await fetchWithAuth("/v1/templates");

    expect(response.status).toBe(200);
    expect(sent.at(-1)?.authorization).toBe(`Bearer ${tokenOf("ann", "other tab")}`);
    expect(store.get("refresh_token")).toBe(tokenOf("ann", "other tab"));
    expect(revoked()).toEqual([tokenOf("ann", "fresh refresh")]);
  });

  it("does not repeat the request as another user", async () => {
    whileRefreshing = () => {
      store.set("access_token", tokenOf("bob"));
      store.set("refresh_token", tokenOf("bob"));
    };

    const response = await fetchWithAuth("/v1/templates");

    expect(response.status).toBe(401);
    expect(sent.filter(({ url }) => url === "/v1/templates")).toHaveLength(1);
    expect(store.get("refresh_token")).toBe(tokenOf("bob"));
    expect(revoked()).toEqual([tokenOf("ann", "fresh refresh")]);
  });
});

// Bob signs in in another tab while requests of Ann are on their way.
describe("requests of two users", () => {
  const reload = vi.fn();
  const navigate = vi.fn();
  let auth: typeof import("../auth");
  let store: Map<string, string>;
  let sentBy: (string | null)[];
  /** The refresh tokens sent with the requests to switch, and the ones made unusable. */
  let switches: string[];
  /** The body of the last request to accept an invitation. */
  let acceptBody: unknown;
  let revoked: string[];
  /** Resolves the oldest request that waits for an answer. */
  let answers: ((response: Response) => void)[];

  const signIn = (user: string, id = "1") => {
    store.set("access_token", tokenOf(user, `access ${id}`));
    store.set("refresh_token", tokenOf(user, `refresh ${id}`));
  };
  const answer = async (status: number, data?: object) => {
    answers.shift()!(new Response(JSON.stringify({ data }), { status }));
    await vi.advanceTimersByTimeAsync(0);
  };
  const userOf = (authorization: string | null) => authorization && JSON.parse(atob(authorization.split(".")[1])).sub;
  const post = () => auth.fetchWithAuth("/v1/templates", { method: "POST", body: "{}" });

  beforeEach(async () => {
    vi.useFakeTimers();
    vi.resetModules();
    auth = await import("../auth");
    auth.setAuthNavigate(navigate);
    store = new Map();
    sentBy = [];
    answers = [];
    switches = [];
    revoked = [];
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
      if (url === "/v1/organizations/acme/switch" || url === "/v1/invitations/accept") {
        switches.push(JSON.parse(String(options.body)).refresh_token);
      }
      if (url === "/v1/invitations/accept") {
        acceptBody = JSON.parse(String(options.body));
      }
      if (url === "/v1/auth/signout") {
        revoked.push(JSON.parse(String(options.body)).refresh_token);
        return Promise.resolve(new Response("{}"));
      }
      if (url === "/v1/templates") {
        sentBy.push(userOf(new Headers(options.headers).get("Authorization")));
      }
      return new Promise((resolve) => answers.push(resolve));
    });
    signIn("ann");
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
    reload.mockReset();
    navigate.mockReset();
  });

  it("repeats parallel requests with one refresh", async () => {
    const [first, second] = [post(), post()];
    await answer(401);
    await answer(401);
    await answer(200, { access_token: tokenOf("ann", "access 2"), refresh_token: tokenOf("ann", "refresh 2") });
    await answer(200);
    await answer(200);

    expect([(await first).status, (await second).status]).toEqual([200, 200]);
    expect(sentBy).toEqual(["ann", "ann", "ann", "ann"]);
  });

  it("does not repeat parallel requests as Bob who signs in during the refresh", async () => {
    const [first, second] = [post(), post()];
    await answer(401);
    await answer(401);
    signIn("bob");
    await answer(200, { access_token: tokenOf("ann", "access 2"), refresh_token: tokenOf("ann", "refresh 2") });

    expect(sentBy).toEqual(["ann", "ann"]);
    expect([(await first).status, (await second).status]).toEqual([401, 401]);
    expect(store.get("refresh_token")).toBe(tokenOf("bob", "refresh 1"));
  });

  it("does not repeat a request as Bob who has signed in before it is refused", async () => {
    const first = post();
    signIn("bob");
    await answer(401);
    // The refresh is for the pair of Bob and keeps his session alive.
    await answer(200, { access_token: tokenOf("bob", "access 2"), refresh_token: tokenOf("bob", "refresh 2") });

    expect(sentBy).toEqual(["ann"]);
    expect((await first).status).toBe(401);
    expect(store.get("refresh_token")).toBe(tokenOf("bob", "refresh 2"));
  });

  it("does not take the token of Bob after a refresh without an access token", async () => {
    const first = post();
    await answer(200);
    await first;
    store.delete("access_token");

    const second = post();
    signIn("bob");
    await answer(200, { access_token: tokenOf("ann", "access 2"), refresh_token: tokenOf("ann", "refresh 2") });

    expect((await second).status).toBe(401);
    expect(sentBy).toEqual(["ann"]);
  });

  it("reloads instead of sending as Bob before the storage event arrives", async () => {
    const first = post();
    await answer(200);
    await first;
    signIn("bob");

    const second = post();
    expect(sentBy).toEqual(["ann"]);
    expect((await second).status).toBe(401);
    expect(reload).toHaveBeenCalledOnce();
    // The tab is still the one of Ann, so the late event is noticed too.
    const event = new StorageEvent("storage", { key: "access_token", newValue: store.get("access_token") });
    expect(auth.sessionChanged(event)).toBe(true);
  });

  it("lets Bob sign in in the same tab after Ann has signed out", async () => {
    const first = post();
    await answer(200);
    await first;
    await auth.logout();
    signIn("bob");

    const second = post();
    await answer(200);

    expect((await second).status).toBe(200);
    expect(sentBy).toEqual(["ann", "bob"]);
    expect(reload).not.toHaveBeenCalled();
  });

  it("lets Bob sign in in the same tab after the session of Ann has ended", async () => {
    const first = post();
    await answer(401);
    await answer(401);
    await vi.advanceTimersByTimeAsync(1100); // no other tab stores a new pair
    expect((await first).status).toBe(401);
    expect(navigate).toHaveBeenCalledExactlyOnceWith("/auth/signin?redirect=%2Fdashboard%3Fgroup%3Dmine");
    expect(window.dispatchEvent).toHaveBeenCalledOnce(); // nobody keeps what they know about Ann
    signIn("bob");

    const second = post();
    await answer(200);

    expect((await second).status).toBe(200);
    expect(sentBy).toEqual(["ann", "bob"]);
    expect(reload).not.toHaveBeenCalled();
  });

  // The refresh of a removed member gives the personal organization, where the request does not belong.
  it("reloads instead of repeating a request in another organization", async () => {
    const first = post();
    await answer(401);
    await answer(200, {
      access_token: tokenOf("ann", "access 2", "other"),
      refresh_token: tokenOf("ann", "refresh 2", "other")
    });

    expect((await first).status).toBe(401);
    expect(sentBy).toEqual(["ann"]);
    expect(reload).toHaveBeenCalledOnce();
    expect(store.get("refresh_token")).toBe(tokenOf("ann", "refresh 2", "other"));
  });

  describe("switchOrganization", () => {
    /** The pair of Ann in the organization she switches to. */
    const switched = (id: string) => ({
      access_token: tokenOf("ann", `access ${id}`, "acme"),
      refresh_token: tokenOf("ann", `refresh ${id}`, "acme")
    });

    it("stores the pair and reloads the page", async () => {
      const result = auth.switchOrganization("acme");
      await answer(200, switched("2"));

      expect(await result).toBe(true);
      expect(switches).toEqual([tokenOf("ann", "refresh 1")]);
      expect(store.get("access_token")).toBe(tokenOf("ann", "access 2", "acme"));
      expect(store.get("refresh_token")).toBe(tokenOf("ann", "refresh 2", "acme"));
      expect(revoked).toEqual([]);
      expect(reload).toHaveBeenCalledOnce();
    });

    it("leaves everything as it is when the server refuses", async () => {
      const result = auth.switchOrganization("acme");
      await answer(404);

      expect(await result).toBe(false);
      expect(store.get("refresh_token")).toBe(tokenOf("ann", "refresh 1"));
      expect(reload).not.toHaveBeenCalled();
    });

    it("works with an expired access token", async () => {
      const result = auth.switchOrganization("acme");
      await answer(401);
      await answer(200, { access_token: tokenOf("ann", "access 2"), refresh_token: tokenOf("ann", "refresh 2") });
      await answer(200, switched("3")); // the repeated request still names the used refresh token
      await answer(200, switched("4"));

      expect(await result).toBe(true);
      expect(switches.at(-1)).toBe(tokenOf("ann", "refresh 2"));
      expect(store.get("refresh_token")).toBe(tokenOf("ann", "refresh 4", "acme"));
      expect(revoked).toEqual([tokenOf("ann", "refresh 3", "acme")]);
    });

    it("does not overwrite the session of Bob who signs in meanwhile", async () => {
      const result = auth.switchOrganization("acme");
      signIn("bob");
      await answer(200, switched("2"));

      expect(await result).toBe(false);
      expect(store.get("refresh_token")).toBe(tokenOf("bob", "refresh 1"));
      expect(revoked).toEqual([tokenOf("ann", "refresh 2", "acme")]);
      expect(switches).toHaveLength(1);
    });

    it("does not sign Ann in again after a sign-out", async () => {
      const result = auth.switchOrganization("acme");
      await auth.logout();
      await answer(200, switched("2"));

      expect(await result).toBe(false);
      expect(store.size).toBe(0);
      expect(revoked).toEqual([tokenOf("ann", "refresh 1"), tokenOf("ann", "refresh 2", "acme")]);
    });
  });

  describe("acceptInvitation", () => {
    const accepted = (id: string, already_member = false) => ({
      access_token: tokenOf("ann", `access ${id}`, "acme"),
      refresh_token: tokenOf("ann", `refresh ${id}`, "acme"),
      organization_id: "acme",
      already_member
    });

    it("stores the pair of the new organization", async () => {
      const result = auth.acceptInvitation("abc");
      await answer(200, accepted("2", true));

      expect(await result).toEqual({ joined: true, opened: true, alreadyMember: true });
      expect(acceptBody).toEqual({ token: "abc", refresh_token: tokenOf("ann", "refresh 1") });
      expect(switches).toEqual([tokenOf("ann", "refresh 1")]);
      expect(store.get("refresh_token")).toBe(tokenOf("ann", "refresh 2", "acme"));
    });

    it("tells why the server refuses", async () => {
      const result = auth.acceptInvitation("abc");
      answers.shift()!(new Response(JSON.stringify({ code: "invitation_invalid" }), { status: 404 }));

      expect(await result).toEqual({ joined: false, code: "invitation_invalid" });
      expect(store.get("refresh_token")).toBe(tokenOf("ann", "refresh 1"));
    });

    // The invitation works once, so the second try only opens the organization.
    it("works with an expired access token", async () => {
      const result = auth.acceptInvitation("abc");
      await answer(401);
      await answer(200, { access_token: tokenOf("ann", "access 2"), refresh_token: tokenOf("ann", "refresh 2") });
      await answer(200, accepted("3"));
      await answer(200, accepted("4"));

      expect(await result).toEqual({ joined: true, opened: true, alreadyMember: false });
      expect(switches).toEqual([tokenOf("ann", "refresh 1"), tokenOf("ann", "refresh 1"), tokenOf("ann", "refresh 2")]);
      expect(store.get("refresh_token")).toBe(tokenOf("ann", "refresh 4", "acme"));
      expect(revoked).toEqual([tokenOf("ann", "refresh 3", "acme")]);
    });

    it.each([
      ["refused", new Response("{}", { status: 500 })],
      ["lost", null]
    ])("tells that the person is a member when the switch after it is %s", async (_, response) => {
      const result = auth.acceptInvitation("abc");
      store.set("refresh_token", tokenOf("ann", "other tab"));
      await answer(200, accepted("2"));
      answers.shift()!(response ?? (Promise.reject(new TypeError("Failed to fetch")) as unknown as Response));

      expect(await result).toEqual({ joined: true, opened: false, alreadyMember: false });
      expect(store.get("refresh_token")).toBe(tokenOf("ann", "other tab"));
    });

    it("tells that the person is a member when the server has made no pair", async () => {
      const result = auth.acceptInvitation("abc");
      await answer(200, { organization_id: "acme", already_member: false });

      expect(await result).toEqual({ joined: true, opened: false, alreadyMember: false });
      expect(store.get("access_token")).toBe(tokenOf("ann", "access 1"));
      expect(store.get("refresh_token")).toBe(tokenOf("ann", "refresh 1"));
      expect(revoked).toEqual([]);
    });

    it("does not overwrite the session of Bob who signs in meanwhile", async () => {
      const result = auth.acceptInvitation("abc");
      signIn("bob");
      await answer(200, accepted("2"));

      expect(await result).toEqual({ joined: true, opened: false, alreadyMember: false });
      expect(store.get("refresh_token")).toBe(tokenOf("bob", "refresh 1"));
      expect(revoked).toEqual([tokenOf("ann", "refresh 2", "acme")]);
    });
  });
});

describe("sessionChanged", () => {
  const event = (key: string, newValue: string | null) => new StorageEvent("storage", { key, newValue });

  beforeEach(async () => {
    const store = new Map([["access_token", tokenOf("ann")]]);
    vi.stubGlobal("localStorage", { getItem: (key: string) => store.get(key) ?? null });
    vi.stubGlobal("fetch", async () => new Response("{}"));
    await fetchWithAuth("/v1/templates"); // the tab now shows data of ann
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it.each([
    ["another user signs in", "access_token", tokenOf("bob"), true],
    ["the user signs out", "access_token", null, true],
    ["the user switches the organization", "access_token", tokenOf("ann", "2", "acme"), true],
    ["the token is refreshed", "access_token", tokenOf("ann", "2"), false],
    ["something else changes", "locale", "ru", false]
  ])("%s", (_, key, value, want) => {
    expect(sessionChanged(event(key, value))).toBe(want);
  });
});

// A signer has no account: their page must not lose what they have typed.
it("sessionChanged ignores a tab that has sent nothing as a user", async () => {
  vi.resetModules();
  const fresh = await import("../auth");

  expect(fresh.sessionChanged(new StorageEvent("storage", { key: "access_token", newValue: tokenOf("bob") }))).toBe(
    false
  );
});
