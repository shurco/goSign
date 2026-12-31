<!--
  The pages carried over from the old shell without changes. It gives them what the old shell did:
  the padding, the grey page and a parent of a fixed height (the template editor needs it).
-->
<script lang="ts">
  import type { Snippet } from "svelte";

  let { children }: { children?: Snippet } = $props();
</script>

<div class="old-screen">
  {@render children?.()}
</div>

<style>
  .old-screen {
    height: 100%;
    overflow-x: hidden;
    overflow-y: auto;
    padding: var(--space-16) var(--space-24) var(--space-20);
    background: var(--base-surf-page);
  }
</style>
