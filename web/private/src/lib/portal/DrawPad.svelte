<!-- The pad to draw on. The line of ink comes in from the left, the drawing goes on from it. -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import type { Point, Strokes } from "./stroke";

  interface Props {
    strokes: Strokes;
    onchange: (strokes: Strokes) => void;
    /** A line has ended: the time to make the picture, not on every move */
    onend: () => void;
  }

  let { strokes, onchange, onend }: Props = $props();

  /** Where the line of ink runs, a part of the height */
  const BASE = 0.7;

  let width = $state(1);
  let height = $state(1);
  // The one finger or pen that draws: a second finger and a palm do not
  let active: number | null = null;

  const base = $derived((height / width) * BASE);
  const path = $derived.by(() => {
    const first = strokes.lines[0]?.[0];
    const lines = strokes.lines.map((line) => `M${[line[0], ...line].map((p) => `${p.x} ${p.y}`).join("L")}`);
    return first ? `M0 ${base}L${first.x} ${first.y}${lines.join("")}` : "";
  });

  function pointOf(event: PointerEvent): Point {
    const box = (event.currentTarget as Element).getBoundingClientRect();
    return { x: (event.clientX - box.left) / box.width, y: (event.clientY - box.top) / box.width };
  }

  function start(event: PointerEvent): void {
    if (active !== null || !event.isPrimary || event.button > 0) {
      return;
    }
    active = event.pointerId;
    (event.currentTarget as Element).setPointerCapture?.(event.pointerId);
    onchange({ width, lines: [...strokes.lines, [pointOf(event)]] });
  }

  function move(event: PointerEvent): void {
    if (event.pointerId !== active) {
      return;
    }
    const last = strokes.lines[strokes.lines.length - 1];
    onchange({ width, lines: [...strokes.lines.slice(0, -1), [...last, pointOf(event)]] });
  }

  // Lifting the finger ends a line and nothing else; a cancelled pointer keeps what is drawn
  function end(event: PointerEvent): void {
    if (event.pointerId === active) {
      active = null;
      onend();
    }
  }
</script>

<div
  class="pad"
  role="img"
  aria-label={t("portal.signature.pad")}
  bind:clientWidth={width}
  bind:clientHeight={height}
  onpointerdown={start}
  onpointermove={move}
  onpointerup={end}
  onpointercancel={end}
>
  <svg viewBox="0 0 1 {height / width}" preserveAspectRatio="xMinYMin meet">
    <path class="base" d="M0 {base}H1" />
    <path d={path} />
  </svg>
</div>

<style>
  .pad {
    height: 220px;
    margin-inline: calc(-1 * var(--gutter));
    touch-action: none;
    user-select: none;
    cursor: crosshair;
  }
  svg {
    display: block;
    width: 100%;
    height: 100%;
    overflow: visible;
    fill: none;
    stroke: currentColor;
    stroke-width: 4;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
  path {
    vector-effect: non-scaling-stroke;
  }
  .base {
    stroke-dasharray: 1 10;
    opacity: 0.6;
  }
</style>
