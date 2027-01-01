<!-- Step 3: how many rows are ready and which are wrong. -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";
  import { downloadBatchRows } from "@/utils/file";
  import Actions from "./Actions.svelte";
  import type { Batch } from "./batches";
  import RowList from "./RowList.svelte";

  let { batch, onnext, onback }: { batch: Batch; onnext: () => void; onback: () => void } = $props();

  const ready = $derived(batch.counts.ready);
  const invalid = $derived(batch.counts.invalid);
  const again = $derived(`/documents/import${batch.template_id ? `?template=${batch.template_id}` : ""}`);
</script>

<p>
  <b>
    {ready ? t("batches.check.ready", { count: ready }) : t("batches.check.nothing")}
    {invalid ? t("batches.check.invalid", { count: invalid }) : t("batches.check.noErrors")}
  </b>
  {t("batches.check.noDocuments")}
</p>

{#if invalid}
  <RowList {batch} which="invalid" label={t("batches.check.listLabel")} />
  <div class="fix">
    <Button kind="small" onclick={() => downloadBatchRows(batch.id, "invalid")}>{t("batches.check.download")}</Button>
    <Button kind="small" href={again}>{t("batches.check.reupload")}</Button>
  </div>
{/if}

<Actions>
  {#if ready}
    <Button onclick={onnext}>{t(invalid ? "batches.check.skip" : "batches.next")}</Button>
  {/if}
  <Button kind="small" onclick={onback}>{t("common.back")}</Button>
</Actions>
{#if ready && invalid}
  <p class="later">{t("batches.check.later")}</p>
{/if}

<style>
  .fix {
    display: flex;
    flex-wrap: wrap;
    gap: 8px 12px;
    margin-top: 12px;
  }
  .later {
    font-size: 14px;
    color: var(--text-2);
  }
</style>
