<script lang="ts" module>
  import { t } from "@/i18n/index.svelte";

  export interface WebhookDraft {
    /** Not set: a new webhook */
    id?: string;
    url: string;
    events: string[];
    /** Empty keeps the stored one, or has the server make one */
    secret: string;
    enabled: boolean;
    secretSaved: boolean;
  }

  /** The form for a webhook, or for a new one */
  export const draftOf = (webhook?: {
    id: string;
    url: string;
    events: string[];
    enabled: boolean;
    secret_set: boolean;
  }): WebhookDraft => ({
    id: webhook?.id,
    url: webhook?.url ?? "",
    events: [...(webhook?.events ?? ["document.completed"])],
    secret: "",
    enabled: webhook?.enabled ?? true,
    secretSaved: webhook?.secret_set ?? false
  });

  export const eventName = (event: string): string =>
    event === "*" ? t("orgPrefs.allEvents") : t(`orgPrefs.events.${event}`);

  /** What the server sends, see signing.WebhookEvents */
  const EVENTS = [
    "document.created",
    "document.sent",
    "document.completed",
    "document.declined",
    "document.expired",
    "document.voided",
    "document.sealed",
    "signer.opened",
    "signer.signed",
    "signer.declined"
  ];
</script>

<script lang="ts">
  import Switch from "@/components/settings/Switch.svelte";
  import { ApiError, apiPost, apiPut } from "@/services/api";
  import { errorText } from "@/services/api-errors";
  import Button from "@/ui/Button.svelte";
  import Field from "@/ui/Field.svelte";
  import { toast } from "@/ui/toast.svelte";

  interface Props {
    draft: WebhookDraft;
    /** `secret` is the one that the server has made, "" if there is none to show */
    onsaved: (secret: string) => void;
    oncancel: () => void;
  }

  let { draft = $bindable(), onsaved, oncancel }: Props = $props();

  let busy = $state(false);
  let problem = $state("");
  /** The form has been sent: what is missing is said from now on */
  let tried = $state(false);
  // The server decides whether an address is allowed
  const noUrl = $derived(tried && !draft.url.trim());
  const noEvents = $derived(tried && !draft.events.length);

  // "*" of a webhook made by the API stays in the list, so that it can be switched off
  const options = $derived([...new Set([...EVENTS, ...draft.events])]);

  function choose(event: string, on: boolean): void {
    draft.events = on ? [...draft.events, event] : draft.events.filter((chosen) => chosen !== event);
  }

  async function submit(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    tried = true;
    const { id, url, events, secret, enabled } = draft;
    if (!url.trim() || !events.length || busy) {
      return;
    }
    busy = true;
    problem = "";
    try {
      const body = { url, events, secret, enabled };
      let made = "";
      if (id) {
        await apiPut(`/settings/webhooks/${id}`, body);
      } else {
        const { data } = await apiPost<{ secret: string }>("/settings/webhooks", body);
        // A secret that the person has chosen is not shown again
        made = secret ? "" : data.secret;
      }
      toast(t("orgPrefs.webhookSaved"));
      onsaved(made);
    } catch (error) {
      console.error("Failed to save the webhook:", error);
      const forbidden = error instanceof ApiError && error.code === "webhook_url_forbidden";
      problem = forbidden ? t("orgPrefs.urlForbidden") : errorText(error);
    } finally {
      busy = false;
    }
  }
</script>

<form novalidate onsubmit={submit}>
  <Field
    label={t("orgPrefs.url")}
    type="url"
    name="url"
    placeholder="https://example.com/webhook"
    bind:value={draft.url}
    error={noUrl ? t("orgPrefs.urlRequired") : ""}
  />
  <Field
    label={t("orgPrefs.secret")}
    type="password"
    name="secret"
    autocomplete="new-password"
    saved={draft.secretSaved}
    hint={draft.id ? "" : t("orgPrefs.secretHint")}
    bind:value={draft.secret}
  />
  <fieldset aria-describedby="events-error">
    <legend>{t("orgPrefs.eventsTitle")}</legend>
    <ul>
      {#each options as event (event)}
        <li>
          <span>{eventName(event)}<small>{event}</small></span>
          <Switch
            label={eventName(event)}
            bind:checked={() => draft.events.includes(event), (on) => choose(event, on)}
          />
        </li>
      {/each}
    </ul>
    <p id="events-error" class="problem" aria-live="polite">{noEvents ? t("orgPrefs.eventsRequired") : ""}</p>
  </fieldset>
  {#if problem}
    <p class="problem" role="alert">{problem}</p>
  {/if}
  <div class="actions">
    <Button type="submit" {busy}>{t("common.save")}</Button>
    <Button kind="link" disabled={busy} onclick={oncancel}>{t("common.cancel")}</Button>
  </div>
</form>

<style>
  form {
    display: grid;
    gap: 14px;
    margin-block: 12px;
    padding: 16px;
    border: 2px solid var(--ink);
    border-radius: 12px;
  }
  fieldset {
    min-width: 0;
    margin: 0;
    padding: 0;
    border: 0;
  }
  legend {
    padding: 0;
    font-weight: 600;
  }
  ul {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(230px, 1fr));
    column-gap: 24px;
    margin: 4px 0 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: flex;
    align-items: center;
    gap: 10px;
    border-bottom: 1px solid var(--line);
    font-size: 14px;
  }
  span {
    flex: 1;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  small {
    display: block;
    font-size: 12px;
    color: var(--text-2);
  }
  p {
    margin: 0;
  }
  .problem {
    font-weight: 600;
    color: var(--error);
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 20px;
  }
</style>
