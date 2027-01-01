<!-- Step 4 after the start: sent 96 of 214, stopped or done. The server goes on without this page. -->
<script lang="ts">
  import { errorText } from "@/services/api-errors";
  import { t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";
  import Dialog from "@/ui/Dialog.svelte";
  import InkLine from "@/ui/InkLine.svelte";
  import { toastError } from "@/ui/toast.svelte";
  import { downloadBatchRows } from "@/utils/file";
  import Actions from "./Actions.svelte";
  import { cancelBatch, loadBatch, progressOf, type Batch } from "./batches";
  import RowList from "./RowList.svelte";

  const POLL_MS = 2000;

  interface Props {
    batch: Batch;
    /** False for a person who may only look */
    canStop: boolean;
    onchange: (batch: Batch) => void;
  }

  let { batch, canStop, onchange }: Props = $props();

  let stopping = $state(false);

  const running = $derived(batch.state === "running");
  const id = $derived(batch.id);
  const progress = $derived(progressOf(batch.counts, batch.state));

  $effect(() => {
    if (!running) {
      return;
    }
    const asked = id;
    let live = true;
    let timer: ReturnType<typeof setTimeout>;
    const next = () => {
      timer = setTimeout(async () => {
        try {
          const now = await loadBatch(asked);
          if (live) {
            onchange(now);
          }
        } catch (error) {
          console.error("Failed to ask how far the sending is:", error);
        }
        if (live) {
          next();
        }
      }, POLL_MS);
    };
    next();
    return () => {
      live = false;
      clearTimeout(timer);
    };
  });

  async function stop(): Promise<void> {
    try {
      onchange(await cancelBatch(batch.id));
    } catch (error) {
      console.error("Failed to stop a bulk send:", error);
      toastError(errorText(error));
      // Most likely all has gone meanwhile
      await loadBatch(batch.id).then(onchange, console.error);
    }
  }
</script>

<div class="card" data-tone={batch.state === "done" ? "mint" : batch.state === "cancelled" ? "yellow" : "lilac"}>
  <div role="status">
    <h2>
      {#if running}
        {t("batches.progress.running", { sent: progress.sent, total: progress.total })}
      {:else if batch.state === "done"}
        {t("batches.progress.done", { count: progress.sent })}
      {:else}
        {t("batches.progress.stopped")}
      {/if}
    </h2>
  </div>
  <InkLine steps={progress.steps} size="band" names={false} label="" />
  {#if running}
    <p><b>{t("batches.progress.keep")}</b></p>
    <p>{t("batches.progress.return")}</p>
  {:else if batch.state === "cancelled"}
    <p>{t("batches.progress.stoppedText", { sent: progress.sent, cancelled: batch.counts.cancelled })}</p>
  {/if}
  {#if batch.data_erased_at}
    <p>{t("batches.erased.ended")}</p>
  {/if}
  {#if batch.counts.invalid}
    <p>{t("batches.progress.skipped", { count: batch.counts.invalid })}</p>
  {/if}
  {#if batch.counts.failed}
    <p><b>{t("batches.progress.failed", { count: batch.counts.failed })}</b></p>
  {/if}
  <Actions>
    {#if running}
      {#if canStop}
        <Button kind="small" onclick={() => (stopping = true)}>{t("batches.progress.stop")}</Button>
      {/if}
    {:else}
      <Button onclick={() => downloadBatchRows(batch.id)}>{t("batches.progress.download")}</Button>
      <Button kind="small" href="/documents?group=others">{t("batches.progress.toDocuments")}</Button>
    {/if}
  </Actions>
</div>

<!-- Read once the sending has ended: while it runs the list would be out of date -->
{#if batch.counts.failed && !running && !batch.data_erased_at}
  <RowList {batch} which="failed" label={t("batches.progress.failedList")} />
{/if}

<Dialog
  bind:open={stopping}
  title={t("batches.progress.stopTitle")}
  confirm={t("batches.progress.stopConfirm")}
  cancel={t("batches.progress.goOn")}
  onconfirm={stop}
>
  <p>{t("batches.progress.stopText", { count: progress.sent })}</p>
</Dialog>

<style>
  .card {
    padding: 18px 20px;
    border-radius: 18px;
    color: var(--text);
    background: var(--band);
  }
  h2 {
    margin: 0 0 10px;
    font-size: 36px;
  }
  .card p {
    margin: 10px 0 0;
  }
</style>
