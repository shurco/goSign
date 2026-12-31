<!--
  A pull to the right along a row: an ink line follows the finger, and a release past 40 % of the
  width runs the main action of the row. Put it last inside the row, which is what is dragged.
  Touch and pen only. It is silent for a screen reader: the row has a button with the same action.
-->
<script lang="ts">
  import InkLine from "./InkLine.svelte";

  interface Props {
    /** The word of the action. Without it the row does not answer. */
    label?: string;
    onswipe: () => void;
  }

  let { label, onswipe }: Props = $props();

  const EDGE = 24; // the left edge of the screen is "back" in iOS
  const START = 12;
  const SCROLL = 10;
  const SHARE = 0.4;

  let width = $state(0); // of the line
  let full = $state(0); // of the row
  let word = $state(""); // stays while the line goes back, when the action may be gone
  let dragging = $state(false);
  const armed = $derived(width > full * SHARE);

  function follow(node: HTMLElement) {
    const row = node.parentElement!;
    let start: { id: number; x: number; y: number } | null = null;
    let pulled = false;

    function down(event: PointerEvent): void {
      if (!event.isPrimary) {
        return;
      }
      pulled = false;
      dragging = false;
      width = 0;
      // A window opened by the row lies inside it
      const takes =
        label && event.pointerType !== "mouse" && event.clientX >= EDGE && !(event.target as Element).closest("dialog");
      start = takes ? { id: event.pointerId, x: event.clientX, y: event.clientY } : null;
    }

    function move(event: PointerEvent): void {
      if (event.pointerId !== start?.id) {
        return;
      }
      const dx = event.clientX - start.x;
      if (!dragging) {
        const dy = Math.abs(event.clientY - start.y);
        if (dy > SCROLL && dy > dx) {
          start = null; // vertical scroll wins
          return;
        }
        if (dx < START) {
          return;
        }
        dragging = true;
        full = row.getBoundingClientRect().width;
        word = label ?? "";
      }
      width = Math.max(0, dx);
    }

    function end(event: PointerEvent): void {
      if (event.pointerId !== start?.id) {
        return;
      }
      const dx = event.clientX - start.x;
      start = null;
      if (!dragging) {
        return;
      }
      dragging = false;
      pulled = true;
      width = 0;
      if (event.type === "pointerup" && dx > full * SHARE && label) {
        onswipe();
      }
    }

    // The finger that has pulled the row has not pressed what was under it. A key press has no detail.
    function click(event: MouseEvent): void {
      if (pulled && event.detail) {
        event.preventDefault();
        event.stopPropagation();
      }
      pulled = false;
    }

    const listeners = new AbortController();
    const { signal } = listeners;
    row.addEventListener("pointerdown", down, { signal });
    row.addEventListener("pointermove", move, { signal });
    row.addEventListener("pointerup", end, { signal });
    row.addEventListener("pointercancel", end, { signal });
    row.addEventListener("click", click, { signal, capture: true });
    return () => listeners.abort();
  }
</script>

<div
  class={["swipe", { on: label, dragging }]}
  aria-hidden="true"
  data-tone={armed ? "mint" : "ink"}
  style:width="{width}px"
  {@attach follow}
>
  {#if full}
    <div class="pulled" style:width="{full}px">
      <span>{word}</span>
      <InkLine steps={[{ label: word, state: "done" }]} size="row" label="" />
    </div>
  {/if}
</div>

<style>
  /* What the line needs of its row */
  :global(:has(> .swipe)) {
    position: relative;
  }
  /* The browser keeps the vertical scroll and the zoom, the way to the side is ours */
  :global(:has(> .swipe.on)) {
    touch-action: pan-y pinch-zoom;
  }

  .swipe {
    position: absolute;
    inset: 0 auto 0 0;
    overflow: hidden;
    pointer-events: none;
    color: var(--on-band);
    background: var(--band);
    transition: width 0.22s;
  }
  .dragging {
    transition: none;
  }
  /* As wide as the row, so the line does not shrink with the part that is seen */
  .pulled {
    position: relative;
    height: 100%;
  }
  span {
    position: absolute;
    top: 8px;
    left: var(--gutter);
    font: 800 32px/1 var(--font-display);
    white-space: nowrap;
  }
  .pulled :global(.ink) {
    position: absolute;
    bottom: 0;
    left: 0;
  }
</style>
