<script lang="ts">
  import { onMount } from "svelte";
  import { t } from "@/i18n/index.svelte";
  import { setBeforeLeave } from "@/utils/auth";
  import Button from "./Button.svelte";
  import Icon from "./Icon.svelte";
  import { bar, dismiss, flush, hold, undo } from "./toast.svelte";

  const syncHidden = () => hold("hidden", document.hidden);

  onMount(() => {
    syncHidden();
    setBeforeLeave(flush);
  });

  function onfocusout(event: FocusEvent & { currentTarget: HTMLElement }): void {
    if (!event.currentTarget.contains(event.relatedTarget as Node | null)) {
      hold("focus", false);
    }
  }
</script>

<svelte:document onvisibilitychange={syncHidden} />
<!-- A closed tab: the change goes now, or it does not happen and the data stays -->
<svelte:window onpagehide={() => void flush()} />

<!-- Always there, so screen readers hear what appears in it -->
<div
  class="toasts"
  role="group"
  aria-live="polite"
  bind:clientHeight={bar.height}
  onpointerenter={() => hold("pointer", true)}
  onpointerleave={() => hold("pointer", false)}
  onfocusin={() => hold("focus", true)}
  {onfocusout}
>
  {#if bar.notice}
    <div class="ui toast" data-tone={bar.notice.error ? "red" : "ink"}>
      <span class="message">{bar.notice.message}</span>
      {#if bar.notice.link}
        <Button kind="small" href={bar.notice.link.href} onclick={dismiss}>{bar.notice.link.label}</Button>
      {/if}
      <Button kind="link" aria-label={t("common.close")} onclick={dismiss}>
        <Icon name="x" size={20} />
      </Button>
    </div>
  {/if}
  {#if bar.undo}
    <div class="ui toast undo" data-tone="ink">
      <span class="message">{bar.undo.message}</span>
      <Button kind="small" onclick={undo}>{t("toast.undo")}</Button>
    </div>
  {/if}
</div>

<style>
  .toasts {
    position: fixed;
    left: 50%;
    bottom: 20px;
    z-index: 100;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 10px;
    width: max-content;
    max-width: min(600px, calc(100vw - 24px));
    transform: translateX(-50%);
  }
  .toast {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
    box-sizing: border-box;
    min-height: 52px;
    max-width: 100%;
    padding: 4px 10px 4px 24px;
    border-radius: 28px;
    color: var(--on-band);
    background: var(--band);
    box-shadow: 0 0 0 3px var(--paper);
  }
  .message {
    max-height: 40vh;
    overflow-y: auto;
    white-space: pre-line;
    overflow-wrap: anywhere;
  }
  .toast > :global(button) {
    flex: none;
    min-width: 44px;
  }
  .undo > :global(button) {
    border-color: var(--yellow);
    color: var(--ink);
    background: var(--yellow);
  }

  /* On a phone the bar lies above the bottom panel */
  @media (max-width: 767px) {
    .toasts {
      left: 12px;
      right: 12px;
      bottom: calc(74px + env(safe-area-inset-bottom));
      width: auto;
      max-width: none;
      align-items: stretch;
      transform: none;
    }
  }
</style>
