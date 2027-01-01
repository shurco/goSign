import { afterEach, expect, it, vi } from "vitest";
import { form } from "@/editor/testing";
import { startSession } from "@/utils/auth";
import type { Source } from "../send-source";
import { createSending } from "../sending.svelte";

afterEach(() => {
  vi.unstubAllGlobals();
  localStorage.clear();
});

/** A draft as it is opened: the server may still have it with links instead of emails. */
const source: Source = {
  id: "d1",
  templateId: "t1",
  own: null,
  form: form(),
  templateName: "Lease",
  title: "Lease",
  message: "",
  locale: "",
  date: "",
  reminders: "",
  mode: "sequential",
  people: [{ role_id: "r1", name: "Mira", email: "mira@example.test", phone: "" }],
  unsaved: false
};

it("writes an opened draft as the screen shows it before it is sent", async () => {
  startSession(`h.${btoa(JSON.stringify({ sub: "u1", org: "o1" }))}.s`); // without a session nothing reaches fetch
  const requests: { line: string; body: string }[] = [];
  vi.stubGlobal("fetch", (url: string, init?: RequestInit) => {
    requests.push({ line: `${init?.method} ${url}`, body: String(init?.body ?? "") });
    return Promise.resolve(new Response(JSON.stringify({ data: { id: "d1", signers: [] } })));
  });
  const sending = createSending(source, { zone: () => "UTC", onstored: () => {} });
  await sending.send("send");
  expect(requests.map((request) => request.line)).toEqual(["PATCH /v1/documents/d1", "POST /v1/documents/d1/send"]);
  expect(JSON.parse(requests[0].body).signers[0].delivery).toBe("email");
});
