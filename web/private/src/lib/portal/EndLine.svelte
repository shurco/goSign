<!-- The line of ink of a dead end: it shows where the way has stopped. A decoration. -->
<script lang="ts">
  import type { Ending } from "./endings";

  let { ending }: { ending: Ending } = $props();

  const shapes: Partial<Record<Ending, string>> = {
    not_your_turn: "M290 12a10 10 0 1 0 0.1 0",
    expired: "M0 30H100M265 8V56",
    voided: "M50 40L100 8 112 38 164 6 178 40 236 12",
    not_found: "M0 30H130Q168 28 154 8"
  };
  const dots: Partial<Record<Ending, string>> = {
    not_your_turn: "M105 30H260M330 30H390",
    expired: "M112 30H230",
    voided: "M0 30H390",
    not_found: "M245 30H390"
  };
  const solid = $derived(ending === "not_your_turn" ? "M0 30H90" : "");
</script>

<svg viewBox="0 0 390 60" aria-hidden="true">
  <path d="{solid}{shapes[ending] ?? 'M0 30H150'}" />
  <path class="dots" d={dots[ending] ?? "M165 30H390"} />
</svg>

<style>
  svg {
    width: calc(100% + 2 * var(--gutter));
    margin-inline: calc(-1 * var(--gutter));
    fill: none;
    stroke: currentColor;
    stroke-width: 5;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
  .dots {
    stroke-dasharray: 0.1 14;
  }
</style>
