<script lang="ts" module>
  /** The colour has a meaning, see tokens.css */
  export type Tone = "red" | "yellow" | "lilac" | "mint" | "ink" | "plain";
</script>

<script lang="ts">
  import type { HTMLAttributes } from "svelte/elements";

  interface Props extends HTMLAttributes<HTMLDivElement> {
    /** Words next to it must say the same */
    tone: Tone;
  }

  let { tone, class: className, children, ...rest }: Props = $props();
</script>

<div {...rest} class={["band", className]} data-tone={tone}>
  {@render children?.()}
</div>

<style>
  .band {
    position: relative;
    padding-inline: var(--gutter);
    color: var(--text);
    background: var(--band);
    transition: background 0.3s;
  }
</style>
