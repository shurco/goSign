<!-- A panel over the right column, next to the line of its field. The document stays in view. -->
<script lang="ts">
  import type { Snippet } from "svelte";
  import { t } from "@/i18n/index.svelte";
  import Icon from "@/ui/Icon.svelte";

  interface Props {
    title: string;
    icon?: string;
    /** The line that the panel stands next to */
    anchor?: string;
    onback?: () => void;
    onclose: () => void;
    children: Snippet;
  }

  let { title, icon, anchor, onback, onclose, children }: Props = $props();

  let panel = $state<HTMLElement>();
  let top = $state(8);

  $effect(() => {
    const host = panel?.parentElement;
    const line = anchor ? host?.querySelector(`[data-line="${anchor}"]`) : null;
    if (host && line) {
      const below = line.getBoundingClientRect().bottom - host.getBoundingClientRect().top + 6;
      // Not so low that there is no room left for the settings
      top = Math.max(8, Math.min(below, host.clientHeight * 0.4));
    }
  });
</script>

<section
  class="panel ui"
  bind:this={panel}
  aria-label={title}
  data-panel
  style:top="{top}px"
  style:max-height="calc(100% - {top + 8}px)"
>
  <header>
    {#if onback}
      <button type="button" aria-label={t("common.back")} onclick={onback}><Icon name="arrow-left" size={18} /></button>
    {:else if icon}
      <Icon name={icon} size={18} />
    {/if}
    <h2>{title}</h2>
    <button type="button" aria-label={t("common.close")} onclick={onclose}><Icon name="x" size={18} /></button>
  </header>
  <div class="content">{@render children()}</div>
</section>

<style>
  .panel {
    position: absolute;
    right: 8px;
    left: 8px;
    z-index: 5;
    display: flex;
    flex-direction: column;
    border-radius: 14px;
    box-shadow: 0 6px 24px color-mix(in srgb, var(--ink) 30%, transparent);
  }
  header {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 6px 8px 6px 12px;
  }
  h2 {
    flex: 1;
    font-size: 24px;
  }
  button {
    display: grid;
    flex: none;
    place-items: center;
    width: 36px;
    height: 36px;
    border: 0;
    background: none;
    cursor: pointer;
  }
  .content {
    display: flex;
    flex-direction: column;
    gap: 10px;
    overflow-y: auto;
    padding: 4px 12px 14px;
  }
  @media (max-width: 767.98px) {
    .panel {
      top: 0 !important;
      max-height: 100% !important;
    }
  }
  @media (pointer: coarse) {
    button {
      width: 44px;
      height: 44px;
    }
  }
</style>
