import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { takeFromProvider } from "@/components/auth/handoff";
import { ApiError } from "@/services/api";
import Callback from "../callback/+page.svelte";

const goto = vi.fn();
const startSession = vi.fn();
const apiPost = vi.fn(async (_path: string, _body: unknown): Promise<unknown> => ({}));
let page: ReturnType<typeof mount>;

vi.mock("$app/navigation", () => ({ goto: (path: string) => goto(path) }));
vi.mock("@/utils/auth", () => ({ startSession: (token: string) => startSession(token) }));
vi.mock("@/services/api", async (original) => ({
  ...(await original<object>()),
  apiGet: async () => ({ data: { password: true, oidc: { label: "Acme ID" } } }),
  apiPost: (path: string, body: unknown) => apiPost(path, body)
}));

async function open(fragment: string): Promise<void> {
  history.replaceState(null, "", `/auth/callback${fragment}`);
  page = mount(Callback, { target: document.body });
  await new Promise((resolve) => setTimeout(resolve));
  flushSync();
  expect(location.hash).toBe(""); // the code does not stay in the address
}

const text = () => document.body.textContent;

beforeEach(() => {
  goto.mockReset();
  startSession.mockReset();
  apiPost.mockReset();
});

afterEach(() => {
  unmount(page);
  document.body.innerHTML = "";
  sessionStorage.clear();
  takeFromProvider();
});

it("takes the session of the code and goes to the page that was asked for", async () => {
  sessionStorage.setItem("oidc_redirect", "/templates");
  apiPost.mockResolvedValueOnce({ data: { access_token: "token" } });

  await open("#code=abc");

  expect(apiPost).toHaveBeenCalledExactlyOnceWith("/auth/oidc/exchange", { code: "abc" });
  expect(startSession).toHaveBeenCalledExactlyOnceWith("token");
  expect(goto).toHaveBeenCalledExactlyOnceWith("/templates");
});

it("asks for the code of 2FA on the sign-in page", async () => {
  apiPost.mockResolvedValueOnce({ data: { two_factor: true, challenge: "pending-1" } });

  await open("#code=abc");

  expect(goto).toHaveBeenCalledExactlyOnceWith("/auth/signin");
  expect(takeFromProvider()).toEqual({ challenge: "pending-1" });
  expect(startSession).not.toHaveBeenCalled();
});

it("tells why the server has refused the code", async () => {
  apiPost.mockRejectedValueOnce(new ApiError(400, "refused", "sign_in_expired"));

  await open("#code=abc");

  expect(text()).toContain("This sign-in has expired.");
  expect(goto).not.toHaveBeenCalled();
});

it("shows the number of a failed sign-in", async () => {
  await open("#error=failed&request=AB12CD34");

  expect(text()).toContain("Could not sign in through Acme ID. Try again. Request number AB12CD34.");
  expect(apiPost).not.toHaveBeenCalled();
});

it("shows no number that the server has not made", async () => {
  await open("#error=failed&request=Call+%2B1+555");

  expect(text()).not.toContain("555");
});

it("tells that an invitation is needed", async () => {
  await open("#error=invitation_required&request=AB12CD34");

  expect(text()).toContain("You need an invitation");
});

it("sends a person with an unconfirmed address to the password", async () => {
  await open("#error=email_unverified&request=AB12CD34");

  expect(goto).toHaveBeenCalledExactlyOnceWith("/auth/signin");
  expect(takeFromProvider()?.problem).toContain("Acme ID has not confirmed the address");
});
