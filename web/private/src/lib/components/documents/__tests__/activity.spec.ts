import { expect, it } from "vitest";
import { lineSteps, shares } from "../activity";

const count = (steps: { state: string }[], state: string) => steps.filter((step) => step.state === state).length;

it("splits the sent documents into four states", () => {
  const stats = {
    total_submissions: 125,
    completed_submissions: 101,
    in_progress_submissions: 11,
    pending_submissions: 5,
    total_templates: 8,
    total_submitters: 214
  };

  expect(shares(stats)).toEqual({ signed: 101, working: 11, unopened: 5, closed: 8 });
});

it("gives every state with a document a cell, and the line always sixteen", () => {
  const steps = lineSteps({ signed: 997, working: 1, unopened: 1, closed: 1 });

  expect(steps).toHaveLength(16);
  expect(["done", "open", "waiting", "declined"].map((state) => count(steps, state))).toEqual([13, 1, 1, 1]);
});

it("draws nothing of a state without documents", () => {
  const steps = lineSteps({ signed: 1, working: 0, unopened: 0, closed: 2 });

  expect(steps).toHaveLength(16);
  expect(count(steps, "open") + count(steps, "waiting")).toBe(0);
  expect(lineSteps({ signed: 0, working: 0, unopened: 0, closed: 0 })).toEqual([]);
});
