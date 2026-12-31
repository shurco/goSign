// Points and places. A place is in parts 0..1 of the visible page: a rotated page is just a page
// with other proportions.
import type { FieldType } from "./form";

/** Width of a page at 100 % zoom, in CSS pixels. */
export const BASE_WIDTH = 800;
export const ZOOM_MIN = 50;
export const ZOOM_MAX = 200;
export const ZOOM_STEP = 10;

export interface Point {
  x: number;
  y: number;
}

export interface Rect extends Point {
  w: number;
  h: number;
}

/** A box on the screen, as getBoundingClientRect() gives it. */
export interface Box {
  left: number;
  top: number;
  width: number;
  height: number;
}

/** "fit" takes the width of the window. */
export type Zoom = number | "fit";

export function toFraction(screen: Point, box: Box): Point {
  return { x: (screen.x - box.left) / box.width, y: (screen.y - box.top) / box.height };
}

export function toScreen(part: Point, box: Box): Point {
  return { x: box.left + part.x * box.width, y: box.top + part.y * box.height };
}

export function clampZoom(zoom: number): number {
  return Math.min(ZOOM_MAX, Math.max(ZOOM_MIN, Math.round(zoom)));
}

/** The next step of ten from any zoom, also from one that "fit" has given. */
export function stepZoom(zoom: number, direction: 1 | -1): number {
  const steps = zoom / ZOOM_STEP;
  const next = direction > 0 ? Math.floor(steps + 0.001) + 1 : Math.ceil(steps - 0.001) - 1;
  return clampZoom(next * ZOOM_STEP);
}

/** How far to scroll so that a part of a page is under the pointer again after it has changed size. */
export function scrollToKeep(part: Point, box: Box, pointer: Point): Point {
  const now = toScreen(part, box);
  return { x: now.x - pointer.x, y: now.y - pointer.y };
}

/** A frame smaller than this is a click. */
export const MIN_FRAME = { w: 0.012, h: 0.007 };
/** A frame narrower than this, drawn without a type, is a checkbox. */
export const CHECKBOX_FRAME = 0.04;
export const SNAP_PX = 6;

const CHECKBOX_SIDE = 0.032;
const SIZES: Partial<Record<FieldType, [w: number, h: number]>> = {
  signature: [0.24, 0.07],
  // The finished document prints the name and the hash of the file here
  file: [0.24, 0.07],
  initials: [0.1, 0.034],
  stamp: [0.17, 0.13],
  image: [0.2, 0.15],
  radio: [0.22, 0.03],
  multiple: [0.22, 0.03]
};

/** The size of the first field of a type, in parts of the page. `ratio` is height over width. */
export function defaultSize(type: FieldType, ratio: number): { w: number; h: number } {
  if (type === "checkbox") {
    return { w: CHECKBOX_SIDE, h: CHECKBOX_SIDE / ratio };
  }
  const [w, h] = SIZES[type] ?? [0.24, 0.028];
  return { w, h };
}

const round = (value: number) => Math.round(value * 1e6) / 1e6;
const between = (value: number, min: number, max: number) => Math.min(max, Math.max(min, value));

/** The rectangle inside of the page, with the six digits that the server keeps. */
export function clampRect({ x, y, w, h }: Rect): Rect {
  const width = round(between(w, 1e-6, 1));
  const height = round(between(h, 1e-6, 1));
  return { x: round(between(x, 0, 1 - width)), y: round(between(y, 0, 1 - height)), w: width, h: height };
}

export function centered(point: Point, size: { w: number; h: number }): Rect {
  return clampRect({ x: point.x - size.w / 2, y: point.y - size.h / 2, ...size });
}

export function rectBetween(a: Point, b: Point): Rect {
  return { x: Math.min(a.x, b.x), y: Math.min(a.y, b.y), w: Math.abs(a.x - b.x), h: Math.abs(a.y - b.y) };
}

export function isClick(rect: Rect): boolean {
  return rect.w < MIN_FRAME.w || rect.h < MIN_FRAME.h;
}

export function boundsOf(rects: readonly Rect[]): Rect {
  const x = Math.min(...rects.map((rect) => rect.x));
  const y = Math.min(...rects.map((rect) => rect.y));
  return {
    x,
    y,
    w: Math.max(...rects.map((rect) => rect.x + rect.w)) - x,
    h: Math.max(...rects.map((rect) => rect.y + rect.h)) - y
  };
}

/** The shift to the nearest line within reach, 0 without one. */
function pull(value: number, lines: number[], size: number): { shift: number; line?: number } {
  const near = lines
    .filter((line) => Math.abs(line - value) * size <= SNAP_PX)
    .sort((a, b) => Math.abs(a - value) - Math.abs(b - value));
  return near.length ? { shift: near[0] - value, line: near[0] } : { shift: 0 };
}

export interface Snapped {
  rect: Rect;
  /** Where the lines of alignment are drawn */
  guides: { x?: number; y?: number };
}

/** Lines the left edge and the bottom line up with the neighbours, from 6 px on the screen. */
export function snap(rect: Rect, others: readonly Rect[], page: { width: number; height: number }): Snapped {
  const left = pull(
    rect.x,
    others.map((other) => other.x),
    page.width
  );
  const bottom = pull(
    rect.y + rect.h,
    others.map((other) => other.y + other.h),
    page.height
  );
  return {
    rect: { ...rect, x: rect.x + left.shift, y: rect.y + bottom.shift },
    guides: { x: left.line, y: bottom.line }
  };
}

export const overlaps = (a: Rect, b: Rect) => a.x < b.x + b.w && b.x < a.x + a.w && a.y < b.y + b.h && b.y < a.y + a.h;

/** Where a bar of this size covers no other field: left, above, below or right of its own field. */
export function barPosition(target: Rect, others: readonly Rect[], bar: { w: number; h: number }): Point {
  const gap = 0.008;
  const candidates = [
    { x: target.x - bar.w - gap, y: target.y + (target.h - bar.h) / 2 },
    { x: target.x, y: target.y - bar.h - gap },
    { x: target.x, y: target.y + target.h + gap },
    { x: target.x + target.w + gap, y: target.y + (target.h - bar.h) / 2 }
  ].map((point) => ({ x: between(point.x, 0, Math.max(1 - bar.w, 0)), y: point.y, ...bar }));
  const free = candidates.find(
    (candidate) => candidate.y >= 0 && ![target, ...others].some((other) => overlaps(candidate, other))
  );
  const chosen = free ?? candidates[1];
  return { x: chosen.x, y: Math.max(chosen.y, 0) };
}
