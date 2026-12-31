import { afterEach, expect, it, vi } from "vitest";
import { newId } from "./factory";

afterEach(() => vi.unstubAllGlobals());

it("makes a v4 UUID over plain HTTP, where crypto.randomUUID does not exist", () => {
  const getRandomValues = crypto.getRandomValues.bind(crypto);
  vi.stubGlobal("crypto", { getRandomValues });

  const ids = [newId(), newId()];

  for (const id of ids) {
    expect(id).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/);
  }
  expect(ids[0]).not.toBe(ids[1]);
});
