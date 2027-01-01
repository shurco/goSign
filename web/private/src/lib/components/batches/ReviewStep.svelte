<!-- Step 4 before the start: what is about to be sent. The button says how many. -->
<script lang="ts">
  import { errorText } from "@/services/api-errors";
  import { useCurrentUser } from "@/composables/useCurrentUser.svelte";
  import { t } from "@/i18n/index.svelte";
  import { ApiError } from "@/services/api";
  import Button from "@/ui/Button.svelte";
  import { toastError } from "@/ui/toast.svelte";
  import Actions from "./Actions.svelte";
  import { loadBatch, startBatch, type Batch } from "./batches";

  let { batch, onstarted, onback }: { batch: Batch; onstarted: (batch: Batch) => void; onback: () => void } = $props();

  const currentUser = useCurrentUser();
  const mail = $derived(currentUser.profile?.mail_ready !== false);
  let failure = $state("");
  let busy = $state(false);
  /** The list that is being sent, which is in the way of this one */
  let other = $state.raw<{ id: string; file_name: string } | null>(null);

  async function start(): Promise<void> {
    if (busy) {
      return;
    }
    busy = true;
    failure = "";
    other = null;
    try {
      onstarted(await startBatch(batch.id));
    } catch (error) {
      console.error("Failed to start a bulk send:", error);
      failure = errorText(error);
      if (error instanceof ApiError) {
        other = error.code === "batch_running" ? (error.data ?? null) : null;
        // It was started, stopped or erased elsewhere: show what it is now
        if (error.code === "batch_state" || error.code === "batch_erased") {
          toastError(failure);
          await loadBatch(batch.id).then(onstarted, console.error);
        }
      }
    } finally {
      busy = false;
    }
  }
</script>

<table>
  <tbody>
    <tr>
      <th scope="row">{t("batches.template")}</th>
      <td>{batch.template_name || t("batches.list.noTemplate")}</td>
    </tr>
    <tr>
      <th scope="row">{t("batches.review.file")}</th>
      <td>{batch.file_name}</td>
    </tr>
    <tr>
      <th scope="row">{t("batches.review.documents")}</th>
      <td>{batch.counts.ready}</td>
    </tr>
    {#if batch.counts.invalid}
      <tr>
        <th scope="row">{t("batches.review.skipped")}</th>
        <td>{batch.counts.invalid}</td>
      </tr>
    {/if}
  </tbody>
</table>
<p>{mail ? t("batches.review.note") : t("apiErrors.email_not_configured")}</p>
<p class="failure" role="alert">
  {failure}
  {#if other}
    <a href="/documents/import?batch={other.id}">{t("batches.running.open", { file: other.file_name })}</a>
  {/if}
</p>
<Actions>
  <Button {busy} onclick={start}>{t("batches.review.send", { count: batch.counts.ready })}</Button>
  <Button kind="small" onclick={onback}>{t("common.back")}</Button>
</Actions>

<style>
  /* A long name breaks and does not widen the page */
  table {
    width: 100%;
    border-collapse: collapse;
  }
  th,
  td {
    padding: 10px 12px 10px 0;
    border-bottom: 1px solid var(--line);
    text-align: left;
    vertical-align: top;
    overflow-wrap: anywhere;
  }
  th {
    width: 45%;
    font-weight: 400;
  }
  td {
    font-weight: 600;
  }
  .failure {
    font-weight: 600;
    color: var(--error);
    overflow-wrap: anywhere;
  }
  .failure:empty {
    margin: 0;
  }
</style>
