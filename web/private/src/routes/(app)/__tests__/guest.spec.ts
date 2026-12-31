import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { load } from "../+layout";

const open = (path: string) => () => load({ url: new URL(path, "http://localhost") } as Parameters<typeof load>[0]);

beforeEach(() => {
  vi.stubGlobal("localStorage", { getItem: () => null });
});

afterEach(() => {
  vi.unstubAllGlobals();
});

it.each(["/verify", "/verify?document=7c1e"])("lets a guest open %s", (path) => {
  expect(open(path)).not.toThrow();
});

it.each(["/documents", "/verify-email", "/settings"])("sends a guest from %s to sign in", (path) => {
  let thrown: unknown;
  try {
    open(path)();
  } catch (error) {
    thrown = error;
  }

  expect(thrown).toMatchObject({ location: expect.stringContaining("/auth/signin") });
});
