import { describe, expect, it, vi } from "vitest";
import { draftValues } from "../answers";
import { Draft } from "../draft.svelte";
import { field, form } from "./form";

function setup() {
  const values: Record<string, unknown> = { name: "" };
  const sent: { values: Record<string, unknown>; leaving?: boolean }[] = [];
  const releases: (() => void)[] = [];
  const draft = new Draft({
    collect: () => ({ ...values }),
    send: (answers, leaving) => {
      sent.push({ values: answers, leaving });
      return new Promise<void>((resolve) => releases.push(resolve));
    },
    refused: vi.fn()
  });
  return { values, sent, releases, draft };
}

describe("Draft", () => {
  it("writes when the tab is closed", () => {
    const { values, sent, draft } = setup();
    const stop = draft.listen();
    values.name = "Mira";
    window.dispatchEvent(new Event("pagehide"));
    expect(sent).toEqual([{ values: { name: "Mira" }, leaving: true }]);
    stop();
  });

  it("does not let a late answer replace a newer one", async () => {
    const { values, sent, releases, draft } = setup();
    values.name = "M";
    const first = draft.save();
    values.name = "Mira";
    void draft.save();
    expect(sent).toHaveLength(1);
    releases[0]();
    await vi.waitFor(() => expect(sent).toHaveLength(2));
    releases[1]();
    await first;
    expect(sent[1].values).toEqual({ name: "Mira" });
  });

  it("is done only when the server has the newest answers", async () => {
    const { values, releases, draft } = setup();
    values.name = "M";
    void draft.save();
    values.name = "Mira";
    let done = false;
    void draft.save().then(() => (done = true));
    releases[0]();
    await vi.waitFor(() => expect(releases).toHaveLength(2));
    expect(done).toBe(false);
    releases[1]();
    await vi.waitFor(() => expect(done).toBe(true));
  });

  it("says that there is no connection", async () => {
    const draft = new Draft({
      collect: (() => {
        let calls = 0;
        return () => ({ n: calls++ });
      })(),
      send: () => Promise.reject(new TypeError("offline")),
      refused: vi.fn()
    });
    await draft.save();
    expect(draft.offline).toBe(true);
  });

  it("has no signature in the request", () => {
    const document = form(field("name"), field("sign", "signature"), field("stamp", "stamp"));
    const values = { name: "Mira", sign: "data:image/png;base64,x", stamp: "data:image/png;base64,y" };
    expect(draftValues(document, "r1", values)).toEqual({ name: "Mira" });
  });
});
