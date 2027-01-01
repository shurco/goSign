<!-- A short state beside a name: on, off, linked, this session. -->
<script lang="ts">
  import type { Snippet } from "svelte";

  let { tone, children }: { tone?: "mint" | "yellow"; children: Snippet } = $props();
</script>

<span class={{ badge: true, off: !tone }} data-tone={tone}>{@render children()}</span>

<style>
  .badge {
    display: inline-block;
    padding: 2px 10px;
    border-radius: 999px;
    font: 600 13px/1.5 var(--font-text);
    color: var(--text);
    background: var(--band);
    white-space: nowrap;
  }
  .off {
    box-shadow: inset 0 0 0 2px var(--line);
  }
</style>
