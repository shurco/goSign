<!-- What was sent to one address in the last 30 days. A delivery opens under its line. -->
<script lang="ts">
  import Loaded from "@/components/settings/Loaded.svelte";
  import { t } from "@/i18n/index.svelte";
  import { apiPost } from "@/services/api";
  import Button from "@/ui/Button.svelte";
  import Field from "@/ui/Field.svelte";
  import { toast, toastError } from "@/ui/toast.svelte";
  import { codeText, deliveryEvent, loadDeliveries, shortWhen, stateText, type Delivery } from "../log";
  import DeliveryDetail from "./DeliveryDetail.svelte";

  interface Props {
    webhookId: string;
    /** Nothing is sent to an address that is off */
    enabled: boolean;
    /** The part of the log that is on the screen, the newest first */
    deliveries: Delivery[];
    /** Something was sent again: the address may have changed with it */
    onchange: () => void;
  }

  let { webhookId, enabled, deliveries = $bindable(), onchange }: Props = $props();

  let loader: Loaded;
  let cursor = $state("");
  let open = $state("");
  let loadingMore = $state(false);
  let replaying = $state(false);
  let sinceError = $state("");
  // Three days ago, about as long as the tries of a delivery last
  let since = $state(new Date(Date.now() - 3 * 86_400_000).toLocaleDateString("en-CA"));

  async function load(): Promise<void> {
    // What "Show more" has brought stays, as far as one part of the list can hold it
    const limit = Math.min(100, Math.max(20, deliveries.length));
    const part = await loadDeliveries(webhookId, { limit });
    deliveries = part.items;
    cursor = part.next_cursor;
  }

  export async function refresh(): Promise<void> {
    await loader.reload();
  }

  async function more(): Promise<void> {
    loadingMore = true;
    try {
      const part = await loadDeliveries(webhookId, { cursor });
      deliveries = [...deliveries, ...part.items];
      cursor = part.next_cursor;
    } catch (error) {
      console.error("Failed to load more deliveries:", error);
      toastError(error);
    } finally {
      loadingMore = false;
    }
  }

  async function replayFailed(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    sinceError = since ? "" : t("webhookLog.sinceRequired");
    if (!since || replaying) {
      return;
    }
    replaying = true;
    try {
      // From the start of that day where the person is
      const from = new Date(`${since}T00:00:00`).toISOString();
      const { data } = await apiPost<{ replayed: number }>(`/settings/webhooks/${webhookId}/replay`, { since: from });
      toast(data.replayed ? t("webhookLog.replayed", { count: data.replayed }) : t("webhookLog.nothingToReplay"));
      await refresh();
    } catch (error) {
      console.error("Failed to send the failed deliveries again:", error);
      toastError(error);
    } finally {
      replaying = false;
    }
  }

  async function replayed(): Promise<void> {
    await refresh();
    onchange();
  }
</script>

<form novalidate onsubmit={replayFailed}>
  <div class="since">
    <Field label={t("webhookLog.since")} type="date" name="since" bind:value={since} error={sinceError} />
  </div>
  <Button kind="small" type="submit" busy={replaying} disabled={!enabled}>{t("webhookLog.replayFailed")}</Button>
</form>
{#if !enabled}
  <p class="muted">{t("webhookLog.enableFirst")}</p>
{/if}

<Loaded bind:this={loader} {load}>
  {#if deliveries.length}
    <table aria-label={t("webhookLog.logLabel")}>
      <thead>
        <tr>
          <th>{t("webhookLog.when")}</th>
          <th>{t("webhookLog.event")}</th>
          <th>{t("webhookLog.code")}</th>
          <th class="wide">{t("webhookLog.state")}</th>
        </tr>
      </thead>
      <tbody>
        {#each deliveries as delivery (delivery.id)}
          <tr class={["row", delivery.state, { expanded: open === delivery.id }]}>
            <td>{shortWhen(delivery.created_at)}</td>
            <td>
              <button
                type="button"
                aria-expanded={open === delivery.id}
                onclick={() => (open = open === delivery.id ? "" : delivery.id)}
              >
                {deliveryEvent(delivery.event_type)}
              </button>
              <small>
                {delivery.event_type}{delivery.document_id ? ` · ${delivery.document_id.slice(0, 8)}` : ""}
              </small>
              <small class="narrow">{stateText(delivery)}</small>
            </td>
            <td><b>{delivery.tried ? codeText(delivery.status) : "—"}</b></td>
            <td class="wide">{stateText(delivery)}</td>
          </tr>
          {#if open === delivery.id}
            <tr class="expanded">
              <td colspan="4" class="detail">
                <!-- A new try makes what is open out of date -->
                {#key `${delivery.state} ${delivery.tries} ${delivery.next_attempt_at}`}
                  <DeliveryDetail {webhookId} id={delivery.id} {enabled} onchange={replayed} />
                {/key}
              </td>
            </tr>
          {/if}
        {/each}
      </tbody>
    </table>
    <p class="muted">{t("webhookLog.keptDays")}</p>
  {:else}
    <p>{t("webhookLog.empty")}</p>
  {/if}
  {#if cursor}
    <Button kind="small" busy={loadingMore} onclick={more}>{t("webhookLog.more")}</Button>
  {/if}
</Loaded>

<style>
  form {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    gap: 12px;
    margin-bottom: 8px;
  }
  .since {
    width: 210px;
  }
  /* The empty line for the error of the field is under the input, not under the button */
  form > :global(.button) {
    margin-bottom: 4px;
  }
  .muted {
    margin-block: 6px 10px;
    font-size: 13px;
    color: var(--text-2);
  }
  table {
    width: 100%;
    border-collapse: collapse;
  }
  th,
  td {
    padding: 9px 12px 9px 0;
    border-bottom: 1px solid var(--line);
    text-align: left;
    vertical-align: top;
    overflow-wrap: anywhere;
  }
  th {
    font-size: 13px;
    font-weight: 400;
    color: var(--text-2);
    /* Else a short header breaks inside the word on a phone */
    white-space: nowrap;
  }
  /* The colour says what the words of the state say */
  .row td:first-child,
  th:first-child {
    padding-left: 14px;
    white-space: nowrap;
  }
  .pending td:first-child {
    box-shadow: inset 5px 0 var(--yellow);
  }
  .delivered td:first-child {
    box-shadow: inset 5px 0 var(--mint);
  }
  .failed td:first-child {
    box-shadow: inset 5px 0 var(--red);
  }
  .expanded {
    background: var(--hover);
  }
  .expanded td {
    border-bottom-color: transparent;
  }
  .detail {
    padding-left: 14px;
    border-bottom: 1px solid var(--line);
  }
  button {
    min-height: 32px;
    padding: 0;
    border: 0;
    font: 600 1em/1.3 var(--font-text);
    text-align: left;
    color: inherit;
    background: none;
    text-decoration: underline;
    text-underline-offset: 3px;
    cursor: pointer;
  }
  small {
    display: block;
    font-size: 13px;
    color: var(--text-2);
  }
  .narrow {
    display: none;
  }
  @media (max-width: 767.98px) {
    .wide {
      display: none;
    }
    .narrow {
      display: block;
    }
    .since {
      width: 100%;
    }
  }
</style>
