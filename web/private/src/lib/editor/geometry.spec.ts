import { describe, expect, it } from "vitest";
import {
  BASE_WIDTH,
  clampRect,
  defaultSize,
  scrollToKeep,
  snap,
  stepZoom,
  toFraction,
  toScreen,
  type Box
} from "./geometry";

const upright = 1.414;
const rotated = 1 / upright;

describe("points of a page", () => {
  it.each([50, 100, 200].flatMap((zoom) => [upright, rotated].map((ratio) => [zoom, ratio])))(
    "go to parts and back within 0.5 px at %i %% with proportions %f",
    (zoom, ratio) => {
      const width = (BASE_WIDTH * zoom) / 100;
      const box: Box = { left: 13.3, top: -250.7, width, height: width * ratio };
      const point = { x: 101.4, y: 87.9 };
      const back = toScreen(toFraction(point, box), box);
      expect(Math.abs(back.x - point.x)).toBeLessThan(0.5);
      expect(Math.abs(back.y - point.y)).toBeLessThan(0.5);
    }
  );

  it("keeps the point under the pointer when the zoom changes", () => {
    const before: Box = { left: 100, top: 50, width: 800, height: 1000 };
    const pointer = { x: 500, y: 300 };
    const part = toFraction(pointer, before);
    const after: Box = { left: 100, top: 50, width: 1600, height: 2000 };
    const scroll = scrollToKeep(part, after, pointer);
    const scrolled = { ...after, left: after.left - scroll.x, top: after.top - scroll.y };
    expect(toScreen(part, scrolled)).toEqual(pointer);
  });

  it("steps by ten between 50 and 200", () => {
    expect([stepZoom(100, 1), stepZoom(137, 1), stepZoom(137, -1), stepZoom(200, 1), stepZoom(50, -1)]).toEqual([
      110, 140, 130, 200, 50
    ]);
  });
});

describe("snapping", () => {
  const page = { width: 1000, height: 1000 };
  const other = { x: 0.3, y: 0.2, w: 0.2, h: 0.05 };
  const at = (x: number) => snap({ x, y: 0.5, w: 0.2, h: 0.05 }, [other], page);

  it("pulls the left edge from 5 px and leaves it at 7 px", () => {
    expect(at(0.305).rect.x).toBeCloseTo(0.3);
    expect(at(0.305).guides.x).toBe(0.3);
    expect(at(0.307).rect.x).toBe(0.307);
  });

  it("pulls the bottom line", () => {
    const moved = snap({ x: 0.6, y: 0.204, w: 0.1, h: 0.05 }, [other], page);
    expect(moved.rect.y).toBeCloseTo(0.2);
  });

  it("keeps a place inside of the page", () => {
    expect(clampRect({ x: 0.95, y: -0.2, w: 0.2, h: 0.1 })).toEqual({ x: 0.8, y: 0, w: 0.2, h: 0.1 });
  });
});

// The finished document prints the name and the hash of a file, and the server refuses a place without room for them
it("gives a new file field room for a name and a hash", () => {
  expect(defaultSize("file", Math.SQRT2).h).toBeGreaterThanOrEqual(0.07);
});
