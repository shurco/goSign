import { afterEach, expect, it, vi } from "vitest";
import { setLocale } from "@/i18n/index.svelte";
import { apiDelete, apiGet, refusalText } from "../api";

let answer: Response;
let sent: RequestInit;
vi.mock("@/utils/auth", () => ({
  fetchWithAuth: async (_url: string, options: RequestInit) => {
    sent = options;
    return answer;
  }
}));

afterEach(() => setLocale("en"));

it.each([new Response(null, { status: 204 }), new Response("", { status: 200 })])(
  "takes an answer without a body",
  async (response) => {
    answer = response;
    await expect(apiDelete("/settings/webhooks/w1")).resolves.toBeDefined();
  }
);

it("lets a deletion outlive the page", async () => {
  answer = new Response(null, { status: 204 });
  await apiDelete("/templates/t1", { keepalive: true });
  expect(sent).toMatchObject({ method: "DELETE", keepalive: true });
});

it("translates the refusal of a right, and nothing else", async () => {
  const refuse = (status: number, body: object) => (answer = new Response(JSON.stringify(body), { status }));

  refuse(403, { message: "Your role does not allow this", code: "forbidden" });
  await expect(apiGet("/settings/api")).rejects.toMatchObject({
    status: 403,
    code: "forbidden",
    message: "You do not have permission to do this."
  });

  setLocale("ru");
  refuse(403, { message: "Your role does not allow this", code: "forbidden" });
  await expect(apiGet("/settings/api")).rejects.toThrow("У вас нет прав на это действие.");

  refuse(400, { message: "Name is too long", code: "validation_failed" });
  await expect(apiGet("/settings/api")).rejects.toThrow("Name is too long");
});

it.each([
  ["en", "840", "Too many requests. Try again in 14 min."],
  ["en", "1", "Too many requests. Try again in 1 min."],
  ["en", null, "Too many requests. Try again in 1 min."],
  ["de", "61", "Zu viele Anfragen. Versuchen Sie es in 2 Min. erneut."]
] as const)("tells in %s when to try again after %s seconds", async (locale, seconds, text) => {
  setLocale(locale);
  answer = new Response(JSON.stringify({ message: "Too many requests", code: "rate_limited" }), {
    status: 429,
    headers: seconds ? { "Retry-After": seconds } : {}
  });

  const error = await apiGet("/settings/api").catch((e: unknown) => e);
  expect(error).toMatchObject({ status: 429, code: "rate_limited", message: text });
  expect(refusalText(error, "Failed to save")).toBe(text);
  expect(refusalText(new Error("other"), "Failed to save")).toBe("Failed to save");
});

it("tells about a busy server like about too many requests, but not about one that is down", async () => {
  const send = async (headers: Record<string, string>) => {
    answer = new Response(JSON.stringify({ message: "server text", code: "rate_limited" }), { status: 503, headers });
    return apiGet("/templates/from-file").catch((e: unknown) => e);
  };
  expect(await send({ "Retry-After": "60" })).toMatchObject({ message: "Too many requests. Try again in 1 min." });
  expect(await send({})).toMatchObject({ message: "server text" });
});
