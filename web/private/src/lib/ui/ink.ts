/** Geometry of the ink line: a done step leaves loops, a step that waits stays dotted. */

export interface InkStep {
  /** Name of the person or of the field. Never the value of a password: the loops come from it. */
  label: string;
  /** "open" is under way with nothing drawn yet: a plain line, where "next" and "waiting" are dots */
  state: "done" | "open" | "next" | "waiting" | "declined";
  /** Drawn signature as an SVG path with absolute coordinates. It takes the place of the loops. */
  path?: string;
}

export interface InkPart {
  d: string;
  dotted: boolean;
}

const SEGMENTS = 10;

/** A line of how far a job is: the part `done` of `total` in segments of `gone`, the others of `rest`. */
export function progressSteps(done: number, total: number, gone: InkStep["state"], rest: InkStep["state"]): InkStep[] {
  const drawn = total ? Math.floor((SEGMENTS * done) / total) : 0;
  return Array.from({ length: SEGMENTS }, (_, i) => ({ label: String(i), state: i < drawn ? gone : rest }));
}

interface Box {
  x: number;
  y: number; // the base line, the ink goes up from it
  width: number;
  height: number;
}

function hash(text: string): number {
  let result = 2166136261;
  for (const char of text) {
    result = Math.imul(result ^ char.codePointAt(0)!, 16777619);
  }
  return result >>> 0;
}

const point = (x: number, y: number) => `${x.toFixed(1)} ${y.toFixed(1)}`;

/** Loops of a pen. The same text always gives the same loops. */
function loops(text: string, { x, y, width, height }: Box): string {
  const seed = hash(text);
  const count = Math.max(3, Math.min(7, Math.round(width / 22) + (seed % 2)));
  const last = count * 48;
  const points: string[] = [];
  for (let i = 0; i <= last; i++) {
    const t = i / last;
    const turn = 2 * Math.PI * count * t;
    const fade = Math.sqrt(Math.max(0, Math.sin(Math.PI * t))); // small at both ends
    const rise = height * (0.35 + 0.65 * Math.abs(Math.sin(t * (3 + (seed % 5)) + (seed % 7)))) * fade;
    points.push(
      point(x + width * t + (width / count) * 0.42 * Math.sin(turn) * fade, y - rise * (0.5 - 0.5 * Math.cos(turn)))
    );
  }
  return points.join("L");
}

/** Puts a drawn signature into the box and keeps its proportions; undefined if the path is not usable. */
function fitted(path: string, box: Box): string | undefined {
  // Only commands that take pairs of coordinates: with others the numbers are not points
  if (!/^\s*M[MLCQSTZ\d\s,.eE+-]*$/.test(path)) {
    return undefined;
  }
  const number = /[+-]?(?:\d+\.?\d*|\.\d+)(?:e[+-]?\d+)?/gi;
  const values = (path.match(number) ?? []).map(Number);
  if (values.length < 4 || values.length % 2 || !values.every(Number.isFinite)) {
    return undefined;
  }
  const xs = values.filter((_, i) => i % 2 === 0);
  const ys = values.filter((_, i) => i % 2 === 1);
  const [left, right] = [Math.min(...xs), Math.max(...xs)];
  const [top, bottom] = [Math.min(...ys), Math.max(...ys)];
  const scale = Math.min(box.width / (right - left || 1), box.height / (bottom - top || 1));
  const shift = box.x + (box.width - (right - left) * scale) / 2;
  let index = 0;
  return path.replace(number, (value) => {
    const isX = index++ % 2 === 0;
    const placed = isX ? shift + (Number(value) - left) * scale : box.y - (bottom - Number(value)) * scale;
    return ` ${placed.toFixed(1)}`;
  });
}

function part(step: InkStep, x: number, width: number, height: number, stroke: number): InkPart {
  const y = height - stroke;
  const at = (share: number, up = 0) => point(x + width * share, y - up);

  if (step.state === "done") {
    const box = { x: x + width * 0.16, y, width: width * 0.62, height: height - stroke * 2 };
    const drawn = step.path && fitted(step.path, box);
    const d = drawn ? `M${at(0)}L${at(1)}${drawn}` : `M${at(0)}L${at(0.14)}L${loops(step.label, box)}L${at(1)}`;
    return { d, dotted: false };
  }
  if (step.state === "declined") {
    // The line is cut: two strokes across it and a gap between them
    const cut = height * 0.45;
    return {
      d: `M${at(0)}L${at(0.36)}L${at(0.44, cut)}M${at(0.52)}L${at(0.6, cut)}M${at(0.52)}L${at(1)}`,
      dotted: false
    };
  }
  if (step.state === "open") {
    return { d: `M${at(0)}L${at(1)}`, dotted: false };
  }
  const start = Math.min(stroke * 2, width / 2);
  const end = Math.max(width - stroke, width / 2);
  return { d: `M${point(x + start, y)}L${point(x + end, y)}`, dotted: true };
}

/** One part for every step, side by side in a box of `width` by `height`. */
export function inkParts(steps: InkStep[], width: number, height: number, stroke: number): InkPart[] {
  const share = width / steps.length;
  return steps.map((step, i) => part(step, i * share, share, height, stroke));
}
