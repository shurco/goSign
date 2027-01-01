<!-- One address: its state, what can be done with it, and what was sent to it. -->
<script lang="ts">
  import { page } from "$app/state";
  import LeaveGuard from "@/components/settings/LeaveGuard.svelte";
  import Loaded from "@/components/settings/Loaded.svelte";
  import OneTimeSecret from "@/components/settings/OneTimeSecret.svelte";
  import { useSectionHead } from "@/composables/useSectionHead.svelte";
  import { t } from "@/i18n/index.svelte";
  import { apiGet, apiPost, apiPut } from "@/services/api";
  import Band, { type Tone } from "@/ui/Band.svelte";
  import Button from "@/ui/Button.svelte";
  import Dialog from "@/ui/Dialog.svelte";
  import { toastError } from "@/ui/toast.svelte";
  import { formatMoment } from "@/utils/time";
  import DeliveryLine from "../DeliveryLine.svelte";
  import { moment, waitForTry, type Delivery, type FullDelivery, type Webhook } from "../log";
  import WebhookForm, { draftOf, type WebhookDraft } from "../WebhookForm.svelte";
  import DeliveryLog from "./DeliveryLog.svelte";

  const id = page.params.id!;

  let loader: Loaded;
  let log = $state<DeliveryLog>();
  let webhook = $state<Webhook | null>(null);
  let deliveries = $state<Delivery[]>([]);
  /** The open form */
  let draft = $state<WebhookDraft | null>(null);
  let unchanged = "";
  /** A new secret. It cannot be read again. */
  let secret = $state("");
  let previousUntil = $state("");
  let rotating = $state(false);
  let busy = $state(false);
  /** What came of the last test */
  let tested = $state<{ tone: Tone; text: string } | null>(null);

  const dirty = $derived(!!draft && JSON.stringify(draft) !== unchanged);
  const reason = $derived(webhook && !webhook.enabled ? webhook.disabled_reason : "");

  function host(url: string): string {
    try {
      return new URL(url).host;
    } catch {
      return url;
    }
  }

  function headline({ enabled, last_triggered_at, events }: Webhook): string {
    return [
      t(enabled ? "orgPrefs.active" : "orgPrefs.inactive"),
      last_triggered_at
        ? t("webhookLog.lastDelivery", { when: moment(last_triggered_at) })
        : t("webhookLog.noDelivery"),
      events.includes("*") ? t("orgPrefs.allEvents") : t("webhookLog.eventCount", { count: events.length })
    ].join(" · ");
  }

  useSectionHead(() => ({
    title: reason ? t("webhookLog.disabledTitle") : webhook ? host(webhook.url) : t("prefs.sections.webhooks"),
    tone: reason ? "red" : undefined,
    back: { href: "/settings/webhooks", label: t("prefs.sections.webhooks") },
    content: head
  }));

  async function load(): Promise<void> {
    webhook = (await apiGet<Webhook>(`/settings/webhooks/${id}`)).data;
  }

  function edit(): void {
    const next = draftOf(webhook!);
    unchanged = JSON.stringify(next);
    draft = next;
  }

  async function saved(): Promise<void> {
    draft = null;
    await loader.reload();
  }

  async function enable(): Promise<void> {
    const { url, events } = webhook!;
    busy = true;
    try {
      webhook = (await apiPut<Webhook>(`/settings/webhooks/${id}`, { url, events, enabled: true })).data;
    } catch (error) {
      console.error("Failed to switch the webhook on:", error);
      toastError(error);
    } finally {
      busy = false;
    }
  }

  function outcome(delivery: FullDelivery | null): { tone: Tone; text: string } {
    if (!delivery) {
      return { tone: "plain", text: t("webhookLog.testWaiting") };
    }
    const code = delivery.attempts?.at(-1)?.status;
    if (delivery.state === "delivered") {
      return { tone: "mint", text: t("webhookLog.testOk", { code }) };
    }
    return { tone: "red", text: code ? t("webhookLog.testFailed", { code }) : t("webhookLog.testNoAnswer") };
  }

  async function test(): Promise<void> {
    busy = true;
    tested = null;
    try {
      const { data } = await apiPost<{ delivery_id: string }>(`/settings/webhooks/${id}/test`);
      await log?.refresh();
      tested = outcome(await waitForTry(id, data.delivery_id, 0));
      await Promise.all([loader.reload(), log?.refresh()]);
    } catch (error) {
      console.error("Failed to test the webhook:", error);
      toastError(error);
    } finally {
      busy = false;
    }
  }

  async function rotate(): Promise<void> {
    try {
      const { data } = await apiPost<Webhook & { secret: string; previous_until?: string }>(
        `/settings/webhooks/${id}/rotate-secret`
      );
      secret = data.secret;
      previousUntil = data.previous_until ?? "";
      await loader.reload();
    } catch (error) {
      console.error("Failed to change the secret:", error);
      toastError(error);
    }
  }
</script>

{#snippet head()}
  {#if webhook}
    <p class="url">{webhook.url}</p>
    <p class="state">{headline(webhook)}</p>
    {#if deliveries.length}
      <div class="line"><DeliveryLine deliveries={deliveries.slice(0, 8)} size="band" /></div>
    {/if}
    <div class="actions">
      {#if webhook.enabled}
        <Button {busy} onclick={test}>{t("webhookLog.test")}</Button>
        <!-- A second new secret would push away the one that is not saved yet -->
        <Button kind="small" disabled={!!secret} onclick={() => (rotating = true)}>{t("webhookLog.rotate")}</Button>
      {:else}
        <Button {busy} onclick={enable}>{t("webhookLog.enable")}</Button>
      {/if}
      <Button kind="small" disabled={dirty} onclick={edit}>{t("common.edit")}</Button>
    </div>
  {/if}
{/snippet}

<LeaveGuard dirty={dirty || !!secret} />

<Dialog bind:open={rotating} title={t("webhookLog.rotateTitle")} confirm={t("webhookLog.rotate")} onconfirm={rotate}>
  <p>{t("webhookLog.rotateText")}</p>
</Dialog>

<section>
  {#if secret}
    <OneTimeSecret
      title={t("orgPrefs.secretTitle")}
      text={[
        t("orgPrefs.secretText"),
        previousUntil ? t("webhookLog.bothSign", { until: formatMoment(previousUntil) }) : ""
      ].join(" ")}
      value={secret}
      done={t("orgPrefs.secretDone")}
      ondone={() => (secret = "")}
    />
  {/if}
  <Loaded bind:this={loader} {load}>
    {#if reason}
      <p class="why">{t(reason === "gone" ? "webhookLog.goneText" : "webhookLog.failingText")}</p>
    {/if}
    {#if draft}
      <WebhookForm bind:draft onsaved={saved} oncancel={() => (draft = null)} />
    {/if}
    {#if tested}
      <div class="tested" role="status">
        <Band tone={tested.tone}>
          <p>{tested.text}</p>
          <p class="note">{t("webhookLog.testNote")}</p>
        </Band>
      </div>
    {/if}
    <DeliveryLog
      bind:this={log}
      bind:deliveries
      webhookId={id}
      enabled={!!webhook?.enabled}
      onchange={() => loader.reload()}
    />
  </Loaded>
</section>

<style>
  .url,
  .state {
    margin: 0;
    overflow-wrap: anywhere;
  }
  .state {
    font-weight: 600;
  }
  .line {
    margin: 10px calc(-1 * var(--gutter)) 0;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px;
    padding-block: 14px 16px;
  }
  .why {
    margin: 0 0 14px;
  }
  .tested {
    overflow: hidden;
    margin-bottom: 14px;
    border: 2px solid var(--ink);
    border-radius: 12px;
  }
  .tested p {
    margin: 0;
    padding-top: 10px;
    font-weight: 600;
  }
  .tested .note {
    padding-block: 0 10px;
    font-weight: 400;
    color: var(--text-2);
  }
</style>
