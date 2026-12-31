<!-- "Removed. Bring back": it goes away with the next change -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import type { Editor } from "./state.svelte";
  import type { Removal } from "./screen.svelte";

  let { editor, removal }: { editor: Editor; removal: Removal | null } = $props();
</script>

<div class="bar" role="status">
  {#if removal && removal.form === editor.form}
    <div class="note" data-tone="ink">
      <span>{removal.message}</span>
      <button type="button" onclick={editor.undo}>{t("layout.bringBack")}</button>
    </div>
  {/if}
</div>

<style>
  .bar {
    position: fixed;
    bottom: 20px;
    left: 50%;
    z-index: 40;
    transform: translateX(-50%);
    width: max-content;
    max-width: calc(100vw - 24px);
  }
  .note {
    display: flex;
    gap: 16px;
    align-items: center;
    padding: 4px 10px 4px 20px;
    border-radius: 24px;
    color: var(--text);
    background: var(--band);
  }
  button {
    min-height: 44px;
    border: 0;
    font: 700 15px var(--font-text);
    color: inherit;
    background: none;
    text-decoration: underline;
    cursor: pointer;
  }
</style>
