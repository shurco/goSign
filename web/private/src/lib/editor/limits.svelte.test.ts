import { afterEach, expect, it, vi } from "vitest";
import { startSession } from "@/utils/auth";
import { saveAsCopy } from "./api";
import { addFields, FIELD_LIMIT } from "./commands/fields";
import { field, form } from "./testing";

afterEach(() => {
  vi.unstubAllGlobals();
  localStorage.clear();
});

it("adds no field past the most that the server saves", () => {
  const full = form(Array.from({ length: FIELD_LIMIT }, (_, i) => field(`f${i}`)));
  expect(addFields([field("more")])(full)).toBe(full);
});

it("leaves no copy behind that the server has not taken the changes into", async () => {
  startSession(`h.${btoa(JSON.stringify({ sub: "u1", org: "o1" }))}.s`); // without a session nothing reaches fetch
  const requests: string[] = [];
  vi.stubGlobal("fetch", (url: string, init?: RequestInit) => {
    requests.push(`${init?.method} ${url}`);
    const status = init?.method === "PUT" ? 422 : 200;
    return Promise.resolve(new Response(JSON.stringify({ data: { id: "c1", revision: 1 } }), { status }));
  });
  await expect(saveAsCopy("t1", "Copy", form())).rejects.toThrow();
  expect(requests.at(-1)).toBe("DELETE /v1/templates/c1");
});
