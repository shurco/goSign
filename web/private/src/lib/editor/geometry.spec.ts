import { describe, expect, it } from "vitest";
import { BASE_WIDTH, scrollToKeep, stepZoom, toFraction, toScreen, type Box } from "./geometry";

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
