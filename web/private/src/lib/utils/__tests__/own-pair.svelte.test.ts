import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { keepOwnPair } from "../auth";

const tokenOf = (user: string, id = "1") => `header.${btoa(JSON.stringify({ sub: user, org: "home", jti: id }))}.sig`;
const revoke = vi.fn(async (_url: string, _options: RequestInit) => new Response("{}"));

beforeEach(() => {
  localStorage.clear();
  revoke.mockClear();
  vi.stubGlobal("fetch", revoke);
});

afterEach(() => {
  vi.unstubAllGlobals();
});

it("stores the pair of the same user", () => {
  localStorage.setItem("refresh_token", tokenOf("ann"));

  keepOwnPair(tokenOf("ann", "2"), tokenOf("ann", "3"));

  expect(localStorage.getItem("access_token")).toBe(tokenOf("ann", "2"));
  expect(localStorage.getItem("refresh_token")).toBe(tokenOf("ann", "3"));
  expect(revoke).not.toHaveBeenCalled();
});

it.each([
  ["has signed out", null],
  ["is replaced by another user", tokenOf("bob")]
])("revokes the pair when the user %s", (_case, stored) => {
  if (stored) {
    localStorage.setItem("refresh_token", stored);
  }

  keepOwnPair(tokenOf("ann", "2"), tokenOf("ann", "3"));

  expect(localStorage.getItem("refresh_token")).toBe(stored);
  expect(revoke).toHaveBeenCalledOnce();
});
