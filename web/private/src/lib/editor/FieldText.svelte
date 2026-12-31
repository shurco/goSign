<!-- The value of the author as it looks on the page, with a warning when it is cut -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import type { Look } from "./form";

  let { look, text }: { look: Look; text: string } = $props();

  let element = $state<HTMLElement>();
  let width = $state(0);
  let cut = $state(false);

  $effect(() => {
    void [text, width, look];
    cut = !!element && element.scrollWidth > element.clientWidth;
  });
</script>

<span
  class="text"
  bind:this={element}
  bind:clientWidth={width}
  style:font-size="calc(var(--point, 1.3px) * {look.size || 10})"
  style:color={look.color || null}
  style:font-weight={look.style.startsWith("bold") ? 700 : 400}
  style:font-style={look.style.endsWith("italic") ? "italic" : null}
  style:text-align={look.align || null}
>
  {text}
</span>
{#if cut}
  <span class="warning" data-tone="yellow" role="img" aria-label={t("layout.textCut")} title={t("layout.textCut")}>
    !
  </span>
{/if}

<style>
  .text {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    padding-inline: 2px;
    white-space: nowrap;
    line-height: 1.2;
  }
  .warning {
    position: absolute;
    top: -9px;
    right: -9px;
    display: grid;
    place-items: center;
    width: 16px;
    height: 16px;
    border-radius: 50%;
    color: var(--text);
    background: var(--band);
    font-weight: 700;
    font-size: 11px;
  }
</style>
