<!--
  Everybody has signed and the finished PDF is not there yet. The page is read again after 2, 5 and
  10 seconds, then on a press. If the worker has given up, the reason and another try.
-->
<script lang="ts">
  import { onDestroy, onMount, untrack } from "svelte";
  import { t } from "@/i18n/index.svelte";
  import { apiError, apiPost } from "@/services/api";
  import { apiUrl } from "@/services/api-base";
  import Button from "@/ui/Button.svelte";
  import { toastError } from "@/ui/toast.svelte";
  import { fetchWithAuth } from "@/utils/auth";
  import type { JournalEvent } from "./detail";
  import { sealReason } from "./event-text";

  interface Props {
    documentId: string;
    journal: JournalEvent[];
    canWrite: boolean;
    /** Reads the page again */
    onchange: () => Promise<void>;
  }

  let { documentId, journal, canWrite, onchange }: Props = $props();

  const DELAYS = [2000, 5000, 10_000];

  let tries = $state(0);
  let failed = $state(false);
  let asking = $state(false);
  let timer: ReturnType<typeof setTimeout> | undefined;
  let alive = true;

  function schedule(): void {
    clearTimeout(timer);
    if (alive && tries < DELAYS.length) {
      timer = setTimeout(async () => {
        await onchange();
        tries++;
        schedule();
      }, DELAYS[tries]);
    }
  }

  onMount(schedule);
  onDestroy(() => {
    alive = false;
    clearTimeout(timer);
  });

  // The event stays in the journal after another try has started, so only the file tells how it is now
  const failure = $derived(journal.findLast((e) => e.type === "document.seal_failed"));

  async function probe(): Promise<void> {
    try {
      const response = await fetchWithAuth(apiUrl(`/documents/${documentId}/file`), { method: "GET" });
      if (response.ok) {
        await response.body?.cancel();
        await onchange();
        return;
      }
      failed = (await apiError(response)).code === "seal_failed";
    } catch (error) {
      console.error("Failed to ask for the finished file:", error);
    }
  }

  $effect(() => {
    if (failure) {
      untrack(() => void probe());
    }
  });

  async function reseal(): Promise<void> {
    asking = true;
    try {
      await apiPost(`/documents/${documentId}/seal`);
      failed = false;
      tries = 0;
      schedule();
    } catch (error) {
      console.error("Failed to ask for the file again:", error);
      toastError(error);
    } finally {
      asking = false;
    }
  }
</script>

<div class="seal" role="status">
  {#if failed}
    <p><strong>{t("history.sealFailed")}</strong> {sealReason(failure?.data?.reason ?? "")}</p>
    {#if canWrite}
      <Button busy={asking} onclick={reseal}>{t("history.sealAgain")}</Button>
    {/if}
  {:else}
    <p><strong>{t("history.preparing")}</strong></p>
    {#if tries >= DELAYS.length}
      <Button kind="small" onclick={onchange}>{t("history.checkAgain")}</Button>
    {/if}
  {/if}
</div>

<style>
  .seal {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 16px;
  }
  p {
    margin: 0;
  }
</style>
