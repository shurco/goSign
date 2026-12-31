<!-- A copy from this browser to bring back, and changes of somebody else -->
<script lang="ts">
  import { getLocale, t } from "@/i18n/index.svelte";
  import Band from "@/ui/Band.svelte";
  import Button from "@/ui/Button.svelte";
  import type { Session } from "./session.svelte";

  let { session }: { session: Session } = $props();

  let busy = $state(false);
  const at = $derived(session.offer && new Date(session.offer.at).toLocaleString(getLocale()));

  async function run(action: () => Promise<void>): Promise<void> {
    busy = true;
    await action();
    busy = false;
  }

  function open(dialog: HTMLDialogElement) {
    dialog.showModal();
    return () => dialog.close();
  }
</script>

{#if session.offer}
  <Band tone="yellow">
    <div class="offer" role="alert">
      <p>{t("layout.save.offer", { time: at ?? "" })}</p>
      <Button kind="small" onclick={session.restore}>{t("layout.save.restore")}</Button>
      <Button kind="link" onclick={session.discard}>{t("layout.save.discard")}</Button>
    </div>
  </Band>
{/if}

{#if session.autosave.state === "conflict"}
  <!-- Escape does not answer: one of the two has to be chosen -->
  <dialog class="ui" {@attach open} oncancel={(event) => event.preventDefault()} aria-labelledby="conflict-title">
    <h2 id="conflict-title">{t("layout.save.conflictTitle")}</h2>
    <p>{t("layout.save.conflictText")}</p>
    {#if session.problem}<p role="alert">{session.problem}</p>{/if}
    <div class="actions">
      <Button kind="small" {busy} onclick={() => run(session.openNew)}>{t("layout.save.openNew")}</Button>
      <Button {busy} onclick={() => run(session.keepMine)}>{t("layout.save.keepMine")}</Button>
    </div>
  </dialog>
{/if}

<style>
  .offer {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 16px;
    padding-block: 8px;
  }
  .offer p {
    flex: 1;
    margin: 0;
  }
  dialog {
    margin: auto;
    width: min(480px, 100vw - 32px);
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
  .actions {
    display: flex;
    flex-wrap: wrap;
    justify-content: flex-end;
    gap: 10px;
  }
</style>
