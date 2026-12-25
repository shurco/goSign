import { afterEach, expect, it, vi } from "vitest";
import { setLocale } from "@/i18n/index.svelte";
import { apiDelete, apiGet } from "../api";

let answer: Response;
vi.mock("@/utils/auth", () => ({ fetchWithAuth: async () => answer }));

afterEach(() => setLocale("en"));

it.each([new Response(null, { status: 204 }), new Response("", { status: 200 })])(
  "takes an answer without a body",
  async (response) => {
    answer = response;
    await expect(apiDelete("/settings/webhooks/w1")).resolves.toBeDefined();
  }
);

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
