<!-- The record of the document of this server that the QR code on its paper names. No names of people. -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import { ApiError, apiGet, loadErrorText } from "@/services/api";
  import { formatMoment } from "@/utils/time";
  import type { VerifiedDocument } from "./report";

  let { id }: { id: string } = $props();

  const answer = $derived(apiGet<VerifiedDocument>(`/verify/documents/${encodeURIComponent(id)}`));

  const refusal = (error: unknown) =>
    error instanceof ApiError && error.status === 404 ? t("verify.documentMissing") : loadErrorText(error);
</script>

<section>
  <h2>{t("verify.document")}</h2>
  {#await answer}
    <p>{t("common.loading")}</p>
  {:then { data }}
    <!-- "Completed" and its date say it in one line -->
    {#if data.status !== "completed" || !data.completed_at}
      <p class="state">{t(`verify.state.${data.status}`)}</p>
    {/if}
    <dl>
      {#if data.completed_at}
        <dt>{t("verify.completedAt")}</dt>
        <dd>{formatMoment(data.completed_at)}</dd>
      {/if}
      {#if data.sha256}
        <dt>{t("verify.sha256")}</dt>
        <dd class="hash">{data.sha256}</dd>
      {/if}
    </dl>
    <p>{t("verify.uploadOwn")}</p>
  {:catch error}
    <p role="alert">{refusal(error)}</p>
  {/await}
</section>

<style>
  section {
    margin-bottom: 16px;
    padding: 16px;
    border: 2px solid var(--line);
    border-radius: 20px;
  }
  h2 {
    font-size: 30px;
  }
  .state {
    font-weight: 600;
  }
  dt {
    color: var(--text-2);
  }
  dd {
    margin: 0 0 6px;
  }
  .hash {
    font-family: ui-monospace, monospace;
    overflow-wrap: anywhere;
  }
</style>
