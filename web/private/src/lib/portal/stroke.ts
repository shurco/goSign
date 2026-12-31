// A drawn signature. Points are kept as parts of the width of the pad, both x and y, so a turned
// phone changes its size and not its shape. The picture is built at the end.

export interface Point {
  x: number;
  y: number;
}

export interface Strokes {
  /** Width of the pad in CSS pixels, by which the limits are counted */
  width: number;
  lines: Point[][];
}

export type StrokeKind = "signature" | "initials";

/** Pixels of the path and of its width. To be tried on people. */
const LENGTH: Record<StrokeKind, number> = { signature: 140, initials: 60 };
const WIDTH = 40;
/** A line that leaves its chord by less than this is straight: a swipe, not a signature. To be tried on people. */
const FLAT = { pixels: 8, ofChord: 0.06 };
/** Less than this is a touch without a line */
export const DOT_LENGTH = 10;

interface Bounds {
  left: number;
  top: number;
  width: number;
  height: number;
}

export function boundsOf({ lines }: Strokes): Bounds {
  const points = lines.flat();
  if (!points.length) {
    return { left: 0, top: 0, width: 0, height: 0 };
  }
  const xs = points.map((point) => point.x);
  const ys = points.map((point) => point.y);
  const [left, top] = [Math.min(...xs), Math.min(...ys)];
  return { left, top, width: Math.max(...xs) - left, height: Math.max(...ys) - top };
}

export function lengthInPixels({ width, lines }: Strokes): number {
  const lengths = lines.map((line) =>
    line.slice(1).reduce((sum, point, i) => sum + Math.hypot(point.x - line[i].x, point.y - line[i].y), 0)
  );
  return lengths.reduce((sum, length) => sum + length, 0) * width;
}

/** All points by one line: from the first point to the one farthest from it */
function isStraight({ width, lines }: Strokes): boolean {
  const points = lines.flat();
  const from = points[0];
  const gap = (point: Point) => Math.hypot(point.x - from.x, point.y - from.y);
  const to = points.reduce((far, point) => (gap(point) > gap(far) ? point : far), from);
  const chord = gap(to);
  const off = points.map((p) => Math.abs((to.x - from.x) * (p.y - from.y) - (to.y - from.y) * (p.x - from.x)) / chord);
  return Math.max(...off) * width <= Math.max(FLAT.pixels, FLAT.ofChord * chord * width);
}

export function isRealStroke(strokes: Strokes, kind: StrokeKind): boolean {
  return (
    lengthInPixels(strokes) >= LENGTH[kind] && boundsOf(strokes).width * strokes.width >= WIDTH && !isStraight(strokes)
  );
}

/** A path for InkLine that fits the box, centred, with the proportions of the drawing. */
export function toInkPath(strokes: Strokes, box: { width: number; height: number }): string {
  const bounds = boundsOf(strokes);
  const scale = Math.min(box.width / (bounds.width || 1), box.height / (bounds.height || 1));
  const shift = { x: (box.width - bounds.width * scale) / 2, y: (box.height - bounds.height * scale) / 2 };
  const at = (point: Point) =>
    `${(shift.x + (point.x - bounds.left) * scale).toFixed(1)} ${(shift.y + (point.y - bounds.top) * scale).toFixed(1)}`;
  return strokes.lines.map((line) => `M${line.map(at).join("L")}`).join("");
}

const token = (name: string) => getComputedStyle(document.documentElement).getPropertyValue(name).trim();

/** The drawing cut to its ink, on a transparent ground. */
export function toPng(strokes: Strokes): string {
  const bounds = boundsOf(strokes);
  const unit = strokes.width;
  const margin = 6;
  const scale = Math.min(3, 1200 / (bounds.width * unit + 2 * margin));
  const canvas = document.createElement("canvas");
  canvas.width = Math.ceil((bounds.width * unit + 2 * margin) * scale);
  canvas.height = Math.ceil((bounds.height * unit + 2 * margin) * scale);
  const context = canvas.getContext("2d")!;
  context.strokeStyle = token("--ink");
  context.lineWidth = 3 * scale;
  context.lineCap = "round";
  context.lineJoin = "round";
  const x = (point: Point) => ((point.x - bounds.left) * unit + margin) * scale;
  const y = (point: Point) => ((point.y - bounds.top) * unit + margin) * scale;
  for (const line of strokes.lines) {
    context.beginPath();
    context.moveTo(x(line[0]), y(line[0]));
    // A canvas draws nothing for a line of no length
    line.forEach((point) => context.lineTo(x(point) + 0.01, y(point)));
    context.stroke();
  }
  return canvas.toDataURL("image/png");
}

/** A name written in the signature font; a letter it lacks comes from the next font of the list. */
export async function typedPng(text: string): Promise<string> {
  const font = `96px ${token("--font-signature")}`;
  await document.fonts?.load(font, text).catch(() => []);
  const canvas = document.createElement("canvas");
  const context = canvas.getContext("2d")!;
  context.font = font;
  canvas.width = Math.min(2000, Math.ceil(context.measureText(text).width) + 40);
  canvas.height = 160;
  context.font = font; // a new size resets the context
  context.fillStyle = token("--ink");
  context.textBaseline = "middle";
  context.fillText(text, 20, 80, canvas.width - 40);
  return canvas.toDataURL("image/png");
}

export function initialsOf(name: string): string {
  return name
    .split(/[\s-]+/)
    .filter(Boolean)
    .map((word) => [...word][0].toLocaleUpperCase())
    .join("");
}
