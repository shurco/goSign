<!-- The place of a tag that has not become a field, outlined on its page -->
<script lang="ts">
  import type { ImportProblem } from "./import-note.svelte";

  let { problem, pageId }: { problem: ImportProblem | null; pageId: string } = $props();

  // A problem of a whole page has no size
  const box = $derived(problem?.w ? problem : { x: 0, y: 0, w: 1, h: 1 });
</script>

{#if problem?.page_id === pageId}
  {#key problem}
    <span
      class="mark"
      aria-hidden="true"
      style:left="{box.x * 100}%"
      style:top="{box.y * 100}%"
      style:width="{box.w * 100}%"
      style:height="{box.h * 100}%"
      {@attach (node: HTMLElement) => node.scrollIntoView?.({ block: "center", inline: "nearest" })}
    ></span>
  {/key}
{/if}

<style>
  .mark {
    position: absolute;
    box-sizing: border-box;
    border: 3px dashed var(--red);
    pointer-events: none;
  }
</style>
