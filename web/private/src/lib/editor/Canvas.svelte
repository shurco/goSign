<!-- The column with the pages: it scrolls both ways and zooms around the pointer -->
<script lang="ts">
  import { tick, untrack, type Snippet } from "svelte";
  import type { Screen } from "./screen.svelte";
  import type { Editor } from "./state.svelte";
  import { keepUnder, middlePage, scrollToShow } from "./zoom-view";

  let { editor, screen, children }: { editor: Editor; screen: Screen; children: Snippet } = $props();

  const PADDING = 16;
  const WHEEL_STEP = 24;

  let scroller = $state<HTMLElement>();
  let width = $state(0);
  let pointer: { x: number; y: number } | null = null;
  let wheel = 0;
  let pinch = 100;

  $effect(() => {
    if (width) {
      screen.fitWidth = Math.max(width - PADDING * 2, 200);
    }
  });

  // Before the pages change size, so that what is under the pointer can be put back
  $effect.pre(() => {
    void screen.pageWidth;
    if (scroller) {
      const restore = keepUnder(scroller, pointer);
      void tick().then(restore);
    }
  });

  $effect(() => {
    const reveal = editor.reveal;
    if (reveal && scroller) {
      void tick().then(() =>
        untrack(() => {
          const selector = reveal.fieldId ? `[data-field="${reveal.fieldId}"]` : `[data-page="${reveal.pageId}"]`;
          scrollToShow(scroller!, selector, reveal.fieldId ? "center" : "start");
        })
      );
    }
  });

  $effect(() => {
    void editor.form.pages;
    untrack(() => scroller && (screen.currentPage = middlePage(scroller)));
  });

  function onwheel(event: WheelEvent): void {
    if (!event.ctrlKey && !event.metaKey) {
      return;
    }
    event.preventDefault();
    pointer = { x: event.clientX, y: event.clientY };
    wheel += event.deltaY;
    if (Math.abs(wheel) >= WHEEL_STEP) {
      screen.stepZoom(wheel > 0 ? -1 : 1);
      wheel = 0;
    }
  }

  // Safari reports a pinch on a trackpad as gestures, not as a wheel
  function gestures(node: HTMLElement) {
    const start = (event: Event) => {
      event.preventDefault();
      pinch = screen.percent;
    };
    const change = (event: Event) => {
      event.preventDefault();
      screen.setZoom(pinch * (event as Event & { scale: number }).scale);
    };
    node.addEventListener("wheel", onwheel, { passive: false });
    node.addEventListener("gesturestart", start);
    node.addEventListener("gesturechange", change);
    return () => {
      node.removeEventListener("wheel", onwheel);
      node.removeEventListener("gesturestart", start);
      node.removeEventListener("gesturechange", change);
    };
  }
</script>

<svelte:window
  onkeydown={(event) => {
    if (screen.zoomKey(event)) {
      event.preventDefault();
      pointer = null;
    }
  }}
/>

<div
  class="canvas"
  bind:this={scroller}
  bind:clientWidth={width}
  role="presentation"
  data-canvas
  {@attach gestures}
  onpointermove={(event) => (pointer = { x: event.clientX, y: event.clientY })}
  onpointerleave={() => (pointer = null)}
  onscroll={() => (screen.currentPage = middlePage(scroller!))}
>
  <div class="pages">{@render children()}</div>
</div>

<style>
  .canvas {
    flex: 1;
    min-width: 0;
    overflow: auto;
  }
  .pages {
    display: flex;
    flex-direction: column;
    gap: 14px;
    width: max-content;
    min-width: 100%;
    padding: 16px;
    box-sizing: border-box;
  }
</style>
