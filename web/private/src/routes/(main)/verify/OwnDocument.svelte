<script lang="ts">
  import { d, t } from "@/i18n/index.svelte";
  import { ApiError, apiGet, refusalText } from "@/services/api";
  import type { VerifiedDocument } from "./types";

  /** The document of this server that the QR code on its paper names. */
  let { id }: { id: string } = $props();

  const answer = $derived(apiGet<VerifiedDocument>(`/verify/documents/${encodeURIComponent(id)}`));

  const refusal = (error: unknown) =>
    error instanceof ApiError && error.status === 404
      ? t("verify.documentMissing")
      : refusalText(error, t("errors.loadFailed"));
</script>

<section class="rounded border border-gray-300 p-4 text-sm">
  <h2 class="mb-2 font-medium">{t("verify.document")}</h2>
  {#await answer}
    <p>{t("common.loading")}</p>
  {:then { data }}
    <p class="font-medium">{t(`verify.state.${data.status}`)}</p>
    <dl>
      {#if data.completed_at}
        <dt class="text-gray-500">{t("verify.completedAt")}</dt>
        <dd>{d(data.completed_at, "long")}</dd>
      {/if}
      {#if data.sha256}
        <dt class="text-gray-500">{t("verify.sha256")}</dt>
        <dd class="font-mono break-all">{data.sha256}</dd>
      {/if}
    </dl>
  {:catch error}
    <p role="alert">{refusal(error)}</p>
  {/await}
</section>
