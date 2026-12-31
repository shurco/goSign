import { describe, expect, it } from "vitest";
import { initialsOf, isRealStroke, toInkPath, type Strokes } from "../stroke";

/** A drawing on a pad of 300 px, given in pixels */
const drawn = (...lines: [number, number][][]): Strokes => ({
  width: 300,
  lines: lines.map((line) => line.map(([x, y]) => ({ x: x / 300, y: y / 300 })))
});

const wave: [number, number][] = [
  [20, 100],
  [60, 40],
  [90, 110],
  [130, 50],
  [180, 100]
];

describe("isRealStroke", () => {
  it("refuses a dot, taps in one place and a short line", () => {
    expect(isRealStroke(drawn([[10, 10]]), "signature")).toBe(false);
    const taps = Array.from({ length: 20 }, (): [number, number][] => [[10, 10]]);
    expect(isRealStroke(drawn(...taps), "signature")).toBe(false);
    const short: [number, number][] = [
      [0, 0],
      [100, 0]
    ];
    expect(isRealStroke(drawn(short), "signature")).toBe(false);
  });

  it("refuses one straight line, also a long one with the wobble of a finger", () => {
    const flat: [number, number][] = [
      [10, 100],
      [140, 106],
      [280, 101]
    ];
    const slant: [number, number][] = [
      [10, 200],
      [280, 20]
    ];
    const there: [number, number][] = [
      [10, 100],
      [280, 100],
      [10, 101]
    ];
    expect(isRealStroke(drawn(flat), "signature")).toBe(false);
    expect(isRealStroke(drawn(slant), "signature")).toBe(false);
    expect(isRealStroke(drawn(there), "signature")).toBe(false);
    expect(isRealStroke(drawn(flat), "initials")).toBe(false);
  });

  it("takes a signature and initials", () => {
    expect(isRealStroke(drawn(wave), "signature")).toBe(true);
    const initials: [number, number][] = [
      [0, 40],
      [30, 0],
      [60, 40]
    ];
    expect(isRealStroke(drawn(initials), "initials")).toBe(true);
  });
});

describe("toInkPath", () => {
  const numbers = (path: string) => (path.match(/[\d.]+/g) ?? []).map(Number);

  it.each([320, 1440])("fits a box %d px wide", (width) => {
    const values = numbers(toInkPath(drawn(wave), { width, height: 100 }));
    expect(Math.max(...values.filter((_, i) => i % 2 === 0))).toBeLessThanOrEqual(width);
    expect(Math.max(...values.filter((_, i) => i % 2 === 1))).toBeLessThanOrEqual(100);
  });

  it("keeps the shape when the pad changes its width", () => {
    const turned = { ...drawn(wave), width: 700 };
    expect(toInkPath(turned, { width: 200, height: 100 })).toBe(toInkPath(drawn(wave), { width: 200, height: 100 }));
  });
});

it("makes initials from a name", () => {
  expect(initialsOf("mira novak-tan")).toBe("MNT");
});
