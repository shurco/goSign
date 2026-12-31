import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "@/services/api";
import { createAutosave, QUIET_MS } from "./autosave.svelte";
import type { Form } from "./form";
import { form } from "./testing";

beforeEach(() => void vi.useFakeTimers());
afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});

/** A server whose writes wait until the test answers them. */
function setup() {
  let current = form();
  const writes: { sent: Form; revision: number; done: (next: number) => void; fail: (error: unknown) => void }[] = [];
  const keep = vi.fn();
  const drop = vi.fn();
  const autosave = createAutosave({
    form: () => current,
    revision: 1,
    write: (sent, revision) => new Promise((done, fail) => writes.push({ sent, revision, done, fail })),
    keep,
    drop
  });
  const edit = () => {
    current = { ...current, title: `${current.title}!` };
    autosave.change();
  };
  return { autosave, writes, edit, keep, drop, now: () => current };
}

describe("autosave", () => {
  it("never writes twice at once and writes the last of 20 changes", async () => {
    const { autosave, writes, edit, now } = setup();
    for (let i = 0; i < 20; i++) {
      edit();
      await vi.advanceTimersByTimeAsync(100);
    }
    await vi.advanceTimersByTimeAsync(QUIET_MS);
    expect(writes).toHaveLength(1);
    edit();
    await vi.advanceTimersByTimeAsync(20_000);
    expect(writes).toHaveLength(1);
    writes[0].done(2);
    await vi.advanceTimersByTimeAsync(QUIET_MS);
    expect(writes).toHaveLength(2);
    expect(writes[1]).toMatchObject({ revision: 2, sent: now() });
    writes[1].done(3);
    await vi.advanceTimersByTimeAsync(0);
    expect(autosave.state).toBe("saved");
  });

  it("writes at least every ten seconds while the changes go on", async () => {
    const { writes, edit } = setup();
    for (let i = 0; i < 21; i++) {
      edit();
      await vi.advanceTimersByTimeAsync(500);
    }
    expect(writes).toHaveLength(1);
  });

  it("keeps the changes after a conflict", async () => {
    const { autosave, writes, edit, keep, drop } = setup();
    edit();
    await vi.advanceTimersByTimeAsync(QUIET_MS);
    writes[0].fail(new ApiError(409, "changed", "template_changed"));
    await vi.advanceTimersByTimeAsync(60_000);
    edit();
    expect(autosave.state).toBe("conflict");
    expect(writes).toHaveLength(1);
    expect(keep).toHaveBeenCalledTimes(2);
    expect(drop).not.toHaveBeenCalled();
    await expect(autosave.flush()).resolves.toBe(false);
  });

  it("tries again after 2 and 5 seconds and at once when the network is back", async () => {
    const { autosave, writes, edit } = setup();
    edit();
    await vi.advanceTimersByTimeAsync(QUIET_MS);
    writes[0].fail(new TypeError("offline"));
    await vi.advanceTimersByTimeAsync(2000);
    expect(writes).toHaveLength(2);
    writes[1].fail(new TypeError("offline"));
    await vi.advanceTimersByTimeAsync(4000);
    expect(writes).toHaveLength(2);
    autosave.online();
    expect(writes).toHaveLength(3);
  });

  it("ignores the answer to a write of before a reset", async () => {
    const { autosave, writes, edit, now } = setup();
    edit();
    await vi.advanceTimersByTimeAsync(QUIET_MS);
    autosave.reset(now(), 9);
    writes[0].done(2);
    await vi.advanceTimersByTimeAsync(0);
    expect(autosave.revision).toBe(9);
  });
});

describe("saving at once", () => {
  it("writes once on a press before the quiet is over", async () => {
    const { autosave, writes, edit } = setup();
    edit();
    autosave.save();
    expect(autosave.writing).toBe(true);
    autosave.save();
    writes[0].done(2);
    await vi.advanceTimersByTimeAsync(20_000);
    expect(writes).toHaveLength(1);
    expect(autosave.writing).toBe(false);
    expect(autosave.state).toBe("saved");
  });

  it("writes nothing without changes", () => {
    const { autosave, writes } = setup();
    autosave.save();
    expect(writes).toEqual([]);
  });

  it("writes what was changed during a write as soon as a hidden tab can", async () => {
    vi.spyOn(document, "visibilityState", "get").mockReturnValue("hidden");
    const { autosave, writes, edit, now } = setup();
    edit();
    autosave.save();
    edit();
    autosave.save();
    expect(writes).toHaveLength(1);
    writes[0].done(2);
    await vi.advanceTimersByTimeAsync(0);
    expect(writes).toHaveLength(2);
    expect(writes[1].sent).toBe(now());
  });

  it("writes nothing into a conflict", async () => {
    const { autosave, writes, edit } = setup();
    edit();
    autosave.save();
    writes[0].fail(new ApiError(409, "changed"));
    await vi.advanceTimersByTimeAsync(0);
    edit();
    autosave.save();
    await vi.advanceTimersByTimeAsync(20_000);
    expect(writes).toHaveLength(1);
  });
});

describe("leaving the screen", () => {
  it("writes the last changes once and does not try again", async () => {
    const { autosave, writes, edit } = setup();
    edit();
    autosave.close();
    writes[0].fail(new TypeError("offline"));
    await vi.advanceTimersByTimeAsync(60_000);
    expect(writes).toHaveLength(1);
  });
});
