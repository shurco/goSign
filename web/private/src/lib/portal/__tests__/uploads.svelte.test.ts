import { afterEach, expect, it, vi } from "vitest";
import { Uploads } from "../uploads.svelte";

afterEach(() => vi.unstubAllGlobals());

/** The server answers every upload with one refusal */
function refuse(status: number, code: string): void {
  vi.stubGlobal(
    "XMLHttpRequest",
    class {
      status = status;
      responseText = JSON.stringify({ code });
      upload = {};
      onload = () => {};
      open(): void {}
      send(): void {
        queueMicrotask(() => this.onload());
      }
    }
  );
}

it("says which files the server takes, and lets the signer go on", async () => {
  refuse(422, "fields_invalid");
  const done = vi.fn();
  const uploads = new Uploads("secret", done);
  await uploads.send("f", new File(["x"], "a.pdf"));
  expect(uploads.errors).toEqual([["f", { error: "Only PDF, JPEG and PNG files are accepted" }]]);
  expect(uploads.busy).toBe(false);
  expect(done).not.toHaveBeenCalled();
});
