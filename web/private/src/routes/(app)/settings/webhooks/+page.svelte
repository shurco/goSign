<script lang="ts">
  import { onMount } from "svelte";
  import LeaveGuard from "@/components/settings/LeaveGuard.svelte";
  import Loaded from "@/components/settings/Loaded.svelte";
  import OneTimeSecret from "@/components/settings/OneTimeSecret.svelte";
  import ToggleRow from "@/components/settings/ToggleRow.svelte";
  import { isRemoved, onFailedRemoval, removeLater } from "@/components/teams/removals";
  import { t } from "@/i18n/index.svelte";
  import { apiPut } from "@/services/api";
  import { loadAll, type ListPart } from "@/services/list";
  import Button from "@/ui/Button.svelte";
  import { toastError } from "@/ui/toast.svelte";
  import DeliveryLine from "./DeliveryLine.svelte";
  import { disabledText, loadDeliveries, type Delivery, type Webhook } from "./log";
  import WebhookForm, { draftOf, eventName, type WebhookDraft } from "./WebhookForm.svelte";

  let loader: Loaded;
  let webhooks = $state<Webhook[]>([]);
  /** The open form */
  let draft = $state<WebhookDraft | null>(null);
  let unchanged = "";
  /** The secret that the server has made for a new webhook. It cannot be read again. */
  let secret = $state("");
  /** The last deliveries of each webhook, for its line */
  let recent = $state<Record<string, Delivery[]>>({});

  const shown = $derived(webhooks.filter((webhook) => !isRemoved(webhook.id)));
  const dirty = $derived(!!draft && JSON.stringify(draft) !== unchanged);

  async function load(): Promise<void> {
    webhooks = (await loadAll<ListPart<Webhook>>("/settings/webhooks")).items;
    void loadLines(webhooks);
  }

  /** The lines are an ornament of the list: it does not wait for them, and shows without them. */
  async function loadLines(list: Webhook[]): Promise<void> {
    // ponytail: one request for each, so only the first 20. A field of the list if there are more.
    for (const { id } of list.slice(0, 20)) {
      try {
        recent[id] = (await loadDeliveries(id, { limit: 8 })).items;
      } catch (error) {
        console.error("Failed to load the deliveries of a webhook:", error);
      }
    }
  }

  function edit(webhook?: Webhook): void {
    const next = draftOf(webhook);
    unchanged = JSON.stringify(next);
    draft = next;
  }

  async function saved(made: string): Promise<void> {
    draft = null;
    // A save of another webhook makes none: the one on the screen stays
    if (made) secret = made;
    await loader.reload();
  }

  async function toggle(webhook: Webhook, enabled: boolean): Promise<void> {
    webhook.enabled = enabled;
    try {
      const { url, events } = webhook;
      await apiPut(`/settings/webhooks/${webhook.id}`, { url, events, enabled });
      // The server forgets why it had switched it off
      if (enabled) webhook.disabled_reason = "";
    } catch (error) {
      console.error("Failed to switch the webhook:", error);
      webhook.enabled = !enabled;
      toastError(error);
    }
  }

  function summary({ events, secret_set }: Webhook): string {
    const names = events.slice(0, 3).map(eventName);
    if (events.length > 3) {
      names.push(t("orgPrefs.moreEvents", { count: events.length - 3 }));
    }
    return [names.join(", "), secret_set ? t("orgPrefs.secretStored") : ""].filter(Boolean).join(" · ");
  }

  onMount(() => onFailedRemoval(() => loader.reload()));
</script>

<LeaveGuard dirty={dirty || !!secret} />

<section>
  {#if secret}
    <OneTimeSecret
      title={t("orgPrefs.secretTitle")}
      text={t("orgPrefs.secretText")}
      value={secret}
      done={t("orgPrefs.secretDone")}
      ondone={() => (secret = "")}
    />
  {/if}
  <Loaded bind:this={loader} {load}>
    <ul>
      {#each shown as webhook (webhook.id)}
        {#if draft?.id === webhook.id}
          <li><WebhookForm bind:draft onsaved={saved} oncancel={() => (draft = null)} /></li>
        {:else}
          <ToggleRow
            name={webhook.url}
            status={t(webhook.enabled ? "orgPrefs.active" : "orgPrefs.inactive")}
            bind:enabled={() => webhook.enabled, (enabled) => toggle(webhook, enabled)}
          >
            {summary(webhook)}
            {#if !webhook.enabled && webhook.disabled_reason}
              <span class="off">{disabledText(webhook.disabled_reason)}</span>
            {/if}
            {#snippet aside()}
              {#if recent[webhook.id]?.length}
                <div class="line"><DeliveryLine deliveries={recent[webhook.id]} size="row" /></div>
              {/if}
            {/snippet}
            {#snippet actions()}
              <Button kind="small" href="/settings/webhooks/{webhook.id}">{t("webhookLog.journal")}</Button>
              <Button kind="small" disabled={dirty} onclick={() => edit(webhook)}>{t("common.edit")}</Button>
              <Button
                kind="small"
                onclick={() =>
                  removeLater(webhook.id, `/settings/webhooks/${webhook.id}`, t("orgPrefs.webhookDeleted"))}
              >
                {t("common.delete")}
              </Button>
            {/snippet}
          </ToggleRow>
        {/if}
      {:else}
        <li>{t("orgPrefs.noWebhooks")}</li>
      {/each}
    </ul>
    {#if draft && !draft.id}
      <WebhookForm bind:draft onsaved={saved} oncancel={() => (draft = null)} />
    {:else}
      <!-- A second new secret would push away the one that is not saved yet -->
      <div class="add">
        <Button disabled={dirty || !!secret} onclick={() => edit()}>{t("orgPrefs.addWebhook")}</Button>
      </div>
    {/if}
  </Loaded>
</section>

<style>
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .add {
    margin-top: 18px;
  }
  .off {
    display: block;
    font-weight: 600;
    color: var(--error);
  }
  .line {
    width: 150px;
  }
  /* A phone has no room for the line beside the text */
  @media (max-width: 767.98px) {
    .line {
      display: none;
    }
  }
</style>
