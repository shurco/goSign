<script lang="ts">
  import type { Snippet } from "svelte";
  import { t } from "@/i18n/index.svelte";
  import Button from "./Button.svelte";

  interface Props {
    open: boolean;
    title: string;
    /** Text of the button that acts */
    confirm: string;
    /** Text of the button that closes, "Cancel" by default */
    cancel?: string;
    danger?: boolean;
    /** True while what the question is about is not there yet: it cannot be confirmed */
    waiting?: boolean;
    /** The window closes when it is done. Return false to keep it open, for example with an error. */
    onconfirm: (event: SubmitEvent) => void | boolean | Promise<void | boolean>;
    /** Fields of the window: they are inside of its form */
    children?: Snippet;
  }

  let {
    open = $bindable(),
    title,
    confirm,
    cancel,
    danger = false,
    waiting = false,
    onconfirm,
    children
  }: Props = $props();

  const titleId = $props.id();
  let dialog: HTMLDialogElement;
  let busy = $state(false);

  // The browser keeps the focus inside, closes on Esc and gives the focus back.
  $effect(() => {
    if (!open) {
      return;
    }
    dialog.showModal();
    // Also when the component goes away: only close() returns the focus
    return () => dialog.close();
  });

  async function submit(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    if (busy) {
      return;
    }
    busy = true;
    try {
      if ((await onconfirm(event)) !== false) {
        open = false;
      }
    } finally {
      busy = false;
    }
  }
</script>

<dialog
  bind:this={dialog}
  data-tone="plain"
  aria-labelledby={titleId}
  oncancel={(event) => busy && event.preventDefault()}
  onclose={(event) => (open = event.currentTarget.open)}
>
  <form onsubmit={submit}>
    <h2 id={titleId}>{title}</h2>
    {@render children?.()}
    <!-- Cancel is the first: without fields it gets the focus, not the action -->
    <div class={["actions", { danger }]}>
      <Button kind="link" disabled={busy} onclick={() => (open = false)}>{cancel ?? t("common.cancel")}</Button>
      <Button type="submit" {busy} disabled={waiting}>{confirm}</Button>
    </div>
  </form>
</dialog>

<style>
  dialog {
    box-sizing: border-box;
    width: min(480px, 100vw - 32px);
    max-height: calc(100dvh - 32px);
    margin: auto;
    padding: 24px;
    border: 0;
    border-radius: 22px;
    font: 400 15px/1.4 var(--font-text);
    color: var(--text);
    background: var(--band);
    overflow-wrap: anywhere;
  }
  dialog::backdrop {
    background: color-mix(in srgb, var(--ink) 50%, transparent);
  }

  h2 {
    margin: 0 0 12px;
    font: 800 36px/0.95 var(--font-display);
    color: inherit;
  }

  .actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: flex-end;
    gap: 8px 20px;
    margin-top: 20px;
  }
  .danger > :global([type="submit"]) {
    --on-band: var(--red);
  }
</style>
