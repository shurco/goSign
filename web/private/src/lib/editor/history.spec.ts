import { describe, expect, it } from "vitest";
import { History, HISTORY_DEPTH } from "./history";

const nudge = { key: "nudge:a", within: 1000 };

describe("History", () => {
  it("joins arrow moves of one second into one step", () => {
    const history = new History<number>();
    history.record(0, nudge, 0);
    history.record(1, nudge, 900);
    history.record(2, nudge, 1800);
    expect(history.undo(3)).toBe(0);
    expect(history.canUndo).toBe(false);
  });

  it("starts another step after a pause, another key or a seal", () => {
    const history = new History<number>();
    history.record(0, nudge, 0);
    history.record(1, nudge, 1500);
    history.record(2, { key: "nudge:b", within: 1000 }, 1600);
    history.seal();
    history.record(3, { key: "nudge:b", within: 1000 }, 1700);
    expect([history.undo(4), history.undo(3), history.undo(2), history.undo(1)]).toEqual([3, 2, 1, 0]);
  });

  it("keeps 100 steps and drops redo after a new change", () => {
    const history = new History<number>();
    for (let i = 0; i < HISTORY_DEPTH + 5; i++) {
      history.record(i);
    }
    let state = HISTORY_DEPTH + 5;
    while (history.canUndo) {
      state = history.undo(state)!;
    }
    expect(state).toBe(5);
    history.record(state);
    expect(history.canRedo).toBe(false);
  });
});
