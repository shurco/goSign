<!-- One delivery: its tries, what the address answered and what was sent. -->
<script lang="ts">
  import Loaded from "@/components/settings/Loaded.svelte";
  import { t } from "@/i18n/index.svelte";
  import { apiPost } from "@/services/api";
  import Button from "@/ui/Button.svelte";
  import { toast, toastError } from "@/ui/toast.svelte";
  import { codeText, loadDelivery, MAX_TRIES, moment, waitForTry, type FullDelivery } from "../log";

  interface Props {
    webhookId: string;
    id: string;
    enabled: boolean;
    /** It was sent again, and later tried */
    onchange: () => void | Promise<void>;
  }

  let { webhookId, id, enabled, onchange }: Props = $props();

  let delivery = $state<FullDelivery | null>(null);
  let busy = $state(false);

  const attempts = $derived(delivery?.attempts ?? []);
  const last = $derived(attempts.at(-1));

  async function load(): Promise<void> {
    delivery = await loadDelivery(webhookId, id);
  }

  function pretty(payload: string): string {
    try {
      return JSON.stringify(JSON.parse(payload), null, 2);
    } catch {
      return payload;
    }
  }

  async function replay(): Promise<void> {
    // A waiting delivery keeps its count of tries, a finished one starts again
    const tries = delivery!.state === "pending" ? delivery!.tries : 0;
    busy = true;
    try {
      await apiPost(`/settings/webhooks/${webhookId}/deliveries/${id}/replay`);
      toast(t("webhookLog.replayQueued"));
      await onchange();
      if (await waitForTry(webhookId, id, tries)) {
        await onchange();
      }
    } catch (error) {
      console.error("Failed to send the delivery again:", error);
      toastError(error);
    } finally {
      busy = false;
    }
  }
</script>

<Loaded {load}>
  {#if delivery}
    <p class="muted">webhook-id <code>{delivery.event_id}</code></p>

    {#if attempts.length}
      <table>
        <thead>
          <tr><th>{t("webhookLog.attempt")}</th><th>{t("webhookLog.status")}</th></tr>
        </thead>
        <tbody>
          {#each attempts as attempt (attempt.at)}
            <tr>
              <td>{moment(attempt.at)}</td>
              <td>
                <b>{codeText(attempt.status)}</b>
                {#if !attempt.status && attempt.error}<small>{attempt.error}</small>{/if}
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    {/if}
    {#if delivery.state === "pending" && delivery.next_attempt_at}
      <p class="muted">{t("webhookLog.next", { time: moment(delivery.next_attempt_at), max: MAX_TRIES })}</p>
    {/if}

    {#if last?.status}
      <h3>{t("webhookLog.answer")}</h3>
      {#if last.response_not_kept}
        <p>{t("webhookLog.notKept")}</p>
      {:else if last.response}
        <pre>{last.response}</pre>
        <p class="muted">{t("webhookLog.firstKB")}</p>
      {:else}
        <p>{t("webhookLog.emptyAnswer")}</p>
      {/if}
    {/if}

    <h3>{t("webhookLog.sent")}</h3>
    <pre>{pretty(delivery.payload)}</pre>

    <Button {busy} disabled={!enabled} onclick={replay}>{t("webhookLog.replayNow")}</Button>
    <p class="muted">{t(enabled ? "webhookLog.replayNote" : "webhookLog.enableFirst")}</p>
  {/if}
</Loaded>

<style>
  p {
    margin: 0 0 10px;
  }
  .muted {
    margin-top: 4px;
    font-size: 13px;
    color: var(--text-2);
  }
  h3 {
    margin: 12px 0 4px;
    font: 600 15px/1.4 var(--font-text);
  }
  table {
    width: 100%;
    border-collapse: collapse;
  }
  th,
  td {
    padding: 6px 12px 6px 0;
    border-bottom: 1px solid var(--line);
    text-align: left;
    vertical-align: top;
  }
  th {
    font-size: 13px;
    font-weight: 400;
    color: var(--text-2);
  }
  small {
    display: block;
    color: var(--text-2);
  }
  pre {
    box-sizing: border-box;
    max-height: 320px;
    margin: 0 0 4px;
    padding: 10px 12px;
    overflow: auto;
    border: 1px solid var(--line);
    border-radius: 8px;
    font:
      13px/1.5 ui-monospace,
      Menlo,
      monospace;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    background: var(--paper);
  }
</style>
