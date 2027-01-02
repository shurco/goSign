<script lang="ts">
  import LeaveGuard from "@/components/settings/LeaveGuard.svelte";
  import { createDraft } from "@/components/settings/server-settings/draft.svelte";
  import Result, { type Outcome } from "@/components/settings/server-settings/Result.svelte";
  import ServerSettings from "@/components/settings/server-settings/ServerSettings.svelte";
  import Switch from "@/components/settings/Switch.svelte";
  import { t } from "@/i18n/index.svelte";
  import { ApiError, apiPost, apiPut } from "@/services/api";
  import { errorText } from "@/services/api-errors";
  import Button from "@/ui/Button.svelte";
  import Field from "@/ui/Field.svelte";
  import { toast } from "@/ui/toast.svelte";

  const draft = createDraft({ enabled: false, account_sid: "", from_number: "", token: "" });
  const form = draft.values;

  let loader = $state<ServerSettings>();
  let tokenSaved = $state(false);
  /** The test goes out with the saved settings, so it is offered only when SMS is saved as on */
  let enabledSaved = $state(false);
  let to = $state("");
  let message = $state("");
  let busy = $state<"" | "save" | "test">("");
  let problem = $state<Outcome | null>(null);
  let tested = $state<Outcome | null>(null);

  function apply(saved: any): void {
    tokenSaved = saved.twilio_auth_token_set;
    enabledSaved = saved.twilio_enabled;
    draft.reset({
      enabled: saved.twilio_enabled,
      account_sid: saved.twilio_account_sid,
      from_number: saved.twilio_from_number,
      token: ""
    });
  }

  async function save(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    if (busy) {
      return;
    }
    busy = "save";
    problem = null;
    try {
      await apiPut("/server/settings/sms", {
        twilio_enabled: form.enabled,
        twilio_account_sid: form.account_sid,
        twilio_from_number: form.from_number,
        ...(form.token && { twilio_auth_token: form.token })
      });
      toast(t("common.saved"));
      await loader!.load();
    } catch (error) {
      problem = { ok: false, text: errorText(error) };
    } finally {
      busy = "";
    }
  }

  /** With what Twilio has answered, if it has */
  function failure(error: unknown): string {
    if (error instanceof ApiError && error.code === "validation_failed") {
      return [t("serverPrefs.sms.testFailed"), error.data?.error].filter(Boolean).join(" ");
    }
    return errorText(error);
  }

  async function sendTest(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    if (busy) {
      return;
    }
    busy = "test";
    tested = null;
    try {
      await apiPost("/server/settings/sms/test", { to_phone: to.trim(), message });
      tested = { ok: true, text: t("serverPrefs.sms.sent", { to: to.trim() }) };
    } catch (error) {
      tested = { ok: false, text: failure(error) };
    } finally {
      busy = "";
    }
  }
</script>

<LeaveGuard dirty={draft.dirty} />

<ServerSettings bind:this={loader} group="sms" {apply}>
  <section>
    <h2>Twilio</h2>
    <form class="fields" onsubmit={save}>
      <Switch label={t("serverPrefs.sms.enabled")} visible bind:checked={form.enabled} />
      <p class="note">{t("serverPrefs.sms.about")}</p>
      {#if form.enabled}
        <Field
          label="Account SID"
          name="account-sid"
          autocomplete="off"
          placeholder="AC…"
          bind:value={form.account_sid}
        />
        <Field
          label="Auth Token"
          type="password"
          name="token"
          autocomplete="new-password"
          saved={tokenSaved}
          bind:value={form.token}
        />
        <Field
          label={t("serverPrefs.sms.fromNumber")}
          type="tel"
          name="from-number"
          placeholder="+15551234567"
          bind:value={form.from_number}
        />
      {/if}
      <div class="actions">
        <Button type="submit" busy={busy === "save"}>{t("common.save")}</Button>
      </div>
      <Result result={problem} />
    </form>
  </section>

  {#if enabledSaved}
    <section>
      <h2>{t("serverPrefs.sms.testHeading")}</h2>
      <form class="fields" onsubmit={sendTest}>
        <Field
          label={t("serverPrefs.sms.testTo")}
          type="tel"
          name="to"
          placeholder="+15551234567"
          required
          bind:value={to}
        />
        <Field
          label={t("serverPrefs.sms.message")}
          name="message"
          placeholder={t("serverPrefs.sms.messagePlaceholder")}
          bind:value={message}
        />
        <p class="note">{t("serverPrefs.sms.testNote")}</p>
        <div class="actions">
          <Button kind="small" type="submit" busy={busy === "test"}>{t("serverPrefs.sms.test")}</Button>
        </div>
        <Result result={tested} />
      </form>
    </section>
  {/if}
</ServerSettings>
