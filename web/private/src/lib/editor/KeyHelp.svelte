<!-- The list of keys, opened with "?" -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";

  let { onclose }: { onclose: () => void } = $props();

  const KEYS: [string, string][] = [
    ["S, T, D, C, I, N", "types"],
    ["Tab, Shift+Tab", "next"],
    ["← ↑ → ↓, Shift", "move"],
    ["Alt + ← ↑ → ↓", "size"],
    ["Enter, Shift+Enter", "enter"],
    ["Ctrl/⌘ + C, X, V, D", "clipboard"],
    ["Ctrl/⌘ + A", "all"],
    ["Ctrl/⌘ + Z, Shift+Z; Ctrl+Y", "undo"],
    ["Ctrl/⌘ + +, −, 0", "zoom"],
    ["Delete, Backspace", "remove"],
    ["Esc", "escape"],
    ["?", "help"]
  ];

  function open(dialog: HTMLDialogElement) {
    dialog.showModal();
    return () => dialog.close();
  }
</script>

<dialog class="ui" {@attach open} {onclose} aria-label={t("layout.keys.title")}>
  <h2>{t("layout.keys.title")}</h2>
  <dl>
    {#each KEYS as [keys, what] (what)}
      <dt><kbd>{keys}</kbd></dt>
      <dd>{t(`layout.keys.${what}`)}</dd>
    {/each}
  </dl>
  <Button kind="small" onclick={onclose}>{t("common.close")}</Button>
</dialog>

<style>
  dialog {
    margin: auto;
    width: min(560px, 100vw - 32px);
    max-height: calc(100dvh - 32px);
    padding: 24px;
    border: 0;
    border-radius: 22px;
  }
  dialog::backdrop {
    background: color-mix(in srgb, var(--ink) 50%, transparent);
  }
  h2 {
    font-size: 36px;
  }
  dl {
    display: grid;
    grid-template-columns: max-content 1fr;
    gap: 6px 16px;
  }
  dd {
    margin: 0;
  }
  kbd {
    font: 600 13px var(--font-text);
  }
</style>
