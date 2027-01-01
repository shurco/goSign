<!-- "Removed. Bring back": it goes away with the next change -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import { bar as toasts } from "@/ui/toast.svelte";
  import type { Editor } from "./state.svelte";
  import type { Removal } from "./screen.svelte";

  let { editor, removal }: { editor: Editor; removal: Removal | null } = $props();
</script>

<div class="bar" role="status" style:--toasts="{toasts.height && toasts.height + 10}px">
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
  /* The messages lie at the same place here. On a phone they are higher, see ToastBar. */
  @media (min-width: 768px) {
    .bar {
      bottom: calc(20px + var(--toasts));
    }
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
