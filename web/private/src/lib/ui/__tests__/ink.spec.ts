import { describe, expect, it } from "vitest";
import { inkParts, type InkStep } from "../ink";

const done = (label: string, path?: string): InkStep => ({ label, state: "done", path });
const HEIGHT = 34;
const STROKE = 2.6;

const parts = (steps: InkStep[], width = 300) => inkParts(steps, width, HEIGHT, STROKE).map((part) => part.d);

/** Coordinates of a path as [x, y][]. */
const points = (d: string) =>
  [...d.matchAll(/(-?[\d.]+)[ ,]+(-?[\d.]+)/g)].map(([, x, y]) => [Number(x), Number(y)] as const);

function expectInside(d: string, left: number, right: number): void {
  expect(d).not.toContain("NaN");
  for (const [x, y] of points(d)) {
    expect(x).toBeGreaterThanOrEqual(left - 0.1);
    expect(x).toBeLessThanOrEqual(right + 0.1);
    expect(y).toBeGreaterThanOrEqual(0);
    expect(y).toBeLessThanOrEqual(HEIGHT);
  }
}

describe("inkParts", () => {
  it("gives the same line for the same name and another one for another name", () => {
    expect(parts([done("Anna Lebedeva")])).toEqual(parts([done("Anna Lebedeva")]));
    expect(parts([done("Anna Lebedeva")])).not.toEqual(parts([done("Mira Novak")]));
  });

  it.each([1, 3, 12])("keeps %i steps in their own part of the box at any width", (count) => {
    for (const width of [64, 390, 960, 1920]) {
      for (const state of ["done", "next", "waiting", "declined"] as const) {
        const steps = Array.from({ length: count }, (_, i) => ({ label: `Signer ${i}`, state }));
        const share = width / count;
        parts(steps, width).forEach((d, i) => expectInside(d, i * share, (i + 1) * share));
      }
    }
  });

  it.each(["", "ж".repeat(80), "👩‍⚖️🖋️"])("draws the name %j", (label) => {
    const [d] = parts([done(label)]);
    expect(points(d).length).toBeGreaterThan(100);
    expectInside(d, 0, 300);
  });

  it("leaves dots for those who have not signed and a gap for a refusal", () => {
    const [signed, next, waiting, declined] = inkParts(
      [done("A"), { label: "B", state: "next" }, { label: "C", state: "waiting" }, { label: "D", state: "declined" }],
      400,
      HEIGHT,
      STROKE
    );
    expect([signed, next, waiting, declined].map((part) => part.dotted)).toEqual([false, true, true, false]);
    expect(signed.d.match(/M/g)).toHaveLength(1);
    expect(declined.d.match(/M/g)!.length).toBeGreaterThan(1);
  });

  it("draws an open step as a plain line over its whole width", () => {
    const [, open] = inkParts([done("A"), { label: "B", state: "open" }], 300, HEIGHT, STROKE);

    expect(open).toEqual({ d: "M150.0 31.4L300.0 31.4", dotted: false });
  });

  it("puts a drawn signature into the box of its step", () => {
    const [, d] = parts([done("A"), done("B", "M1000 2000C1200,1800 1300 2100 1400-50L900 2500")]);
    expectInside(d, 150, 300);
    expect(d).toContain("C");
    expect(d).not.toEqual(parts([done("A"), done("B")])[1]);
  });

  it.each(["", "M 1 2", "M0 0H10V10", "m0 0l5 5", "M0 0L5", "M0 0L1e999 5", "<script>"])(
    "falls back to loops for the path %j",
    (path) => expect(parts([done("A", path)])).toEqual(parts([done("A")]))
  );
});
