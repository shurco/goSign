import { describe, expect, it } from "vitest";
import { useUploads } from "../useUploads.svelte";

describe("useUploads", () => {
  it("is busy until the last upload has its answer", async () => {
    const uploads = useUploads();
    const answers: ((why: string | undefined) => void)[] = [];
    const send = () => new Promise<string | undefined>((resolve) => answers.push(resolve));

    const first = uploads.run("a", send);
    const second = uploads.run("b", send);
    expect(uploads.busy).toBe(true);

    answers[0](undefined);
    expect(await first).toBe(true);
    expect(uploads.busy).toBe(true);

    answers[1]("too large");
    expect(await second).toBe(false);
    expect(uploads.busy).toBe(false);
  });

  it("keeps a refusal until the field has another try or another answer", async () => {
    const uploads = useUploads();

    await uploads.run("a", async () => "too large");
    await uploads.run("b", async () => "wrong type");
    expect(uploads.refusals).toEqual(["too large", "wrong type"]);

    await uploads.run("a", async () => undefined);
    expect(uploads.refusals).toEqual(["wrong type"]);

    uploads.forget("b");
    expect(uploads.refusals).toEqual([]);

    await uploads.run("a", async () => "too large");
    uploads.clear();
    expect(uploads.refusals).toEqual([]);
  });

  it("is not busy after an upload that has thrown", async () => {
    const uploads = useUploads();

    await expect(uploads.run("a", () => Promise.reject(new Error("lost")))).rejects.toThrow("lost");
    expect(uploads.busy).toBe(false);
  });
});
