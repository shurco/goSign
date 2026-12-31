// Points and places. A place is in parts 0..1 of the visible page: a rotated page is just a page
// with other proportions.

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
