<!-- The mail server: on the page of the settings and in the step of the first start. -->
<script lang="ts">
  import type { Snippet } from "svelte";
  import { createDraft } from "@/components/settings/server-settings/draft.svelte";
  import Result, { type Outcome } from "@/components/settings/server-settings/Result.svelte";
  import ServerSettings from "@/components/settings/server-settings/ServerSettings.svelte";
  import { useCurrentUser } from "@/composables/useCurrentUser.svelte";
  import { t } from "@/i18n/index.svelte";
  import { ApiError, apiPost, apiPut } from "@/services/api";
  import { errorText } from "@/services/api-errors";
  import Button from "@/ui/Button.svelte";
  import Field from "@/ui/Field.svelte";
  import { toast } from "@/ui/toast.svelte";

  interface Props {
    onsaved?: () => void;
    /** What stands beside the buttons */
    actions?: Snippet;
  }

  let { onsaved, actions }: Props = $props();

  const currentUser = useCurrentUser();

  /** For the guard of the page: one on a page, for all of its forms */
  export function isDirty(): boolean {
    return draft.dirty;
  }

  const draft = createDraft({
    host: "",
    port: "587",
    encryption: "starttls",
    auth: "plain",
    user: "",
    password: "",
    from_email: "",
    from_name: ""
  });
  const form = draft.values;

  let loader = $state<ServerSettings>();
  let provider = "smtp";
  let passwordSaved = $state(false);
  let testTo = $state("");
  let busy = $state<"" | "save" | "test">("");
  // It belongs to what was checked: a change of the form takes it away
  let result = $derived.by<Outcome | null>(() => {
    void JSON.stringify(form);
    return null;
  });

  const signsIn = $derived(form.auth !== "none");

  function apply(saved: any): void {
    provider = saved.provider || "smtp";
    passwordSaved = saved.smtp_pass_set;
    draft.reset({
      host: saved.smtp_host,
      port: saved.smtp_port || "587",
      encryption: saved.smtp_tls,
      auth: saved.smtp_auth,
      user: saved.smtp_user,
      password: "",
      from_email: saved.from_email,
      from_name: saved.from_name
    });
  }

  /** The form in the names of the API. Without a new password the field is left out. */
  function body() {
    return {
      smtp_host: form.host,
      smtp_port: form.port,
      smtp_tls: form.encryption,
      smtp_auth: form.auth,
      smtp_user: form.user,
      ...(form.password && { smtp_pass: form.password }),
      from_email: form.from_email,
      from_name: form.from_name
    };
  }

  async function save(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    if (busy) {
      return;
    }
    busy = "save";
    result = null;
    try {
      await apiPut("/server/settings/email", { provider, ...body() });
      toast(t("common.saved"));
      // Whether a document can go by email comes with the profile, which was read before this save
      await Promise.all([loader!.load(), currentUser.loadUserData()]);
      onsaved?.();
    } catch (error) {
      result = { ok: false, text: errorText(error) };
    } finally {
      busy = "";
    }
  }

  /** Why the test email did not go: the answer of the mail server is shown as it is */
  function failure(error: unknown): string {
    if (error instanceof ApiError && error.code === "smtp_failed") {
      return t(`serverPrefs.smtp.stage.${error.data.stage}`, { answer: error.data.error });
    }
    if (error instanceof ApiError && error.code === "validation_failed") {
      return t("serverPrefs.smtp.incomplete");
    }
    return errorText(error);
  }

  async function sendTest(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    if (busy) {
      return;
    }
    busy = "test";
    result = null;
    try {
      const { data } = await apiPost("/server/settings/email/test", { ...body(), to_email: testTo });
      result = { ok: true, text: t("serverPrefs.smtp.sent", { to: data.to }) };
    } catch (error) {
      result = { ok: false, text: failure(error) };
    } finally {
      busy = "";
    }
  }
</script>

<ServerSettings bind:this={loader} group="email" {apply}>
  <section>
    <h2>{t("serverPrefs.smtp.server")}</h2>
    <!-- A form of its own for the test: Enter in the address must not save the settings -->
    <form id="smtp-test" onsubmit={sendTest}></form>
    <form class="fields" onsubmit={save}>
      <Field label={t("serverPrefs.smtp.host")} name="host" placeholder="smtp.example.com" bind:value={form.host} />
      <Field
        label={t("serverPrefs.smtp.port")}
        type="number"
        name="port"
        min={1}
        max={65535}
        required
        bind:value={form.port}
      />
      <Field
        label={t("serverPrefs.smtp.encryption")}
        type="select"
        name="encryption"
        options={[
          { value: "starttls", label: "STARTTLS" },
          { value: "tls", label: "TLS" },
          { value: "none", label: t("serverPrefs.smtp.noEncryption") }
        ]}
        bind:value={form.encryption}
      />
      <Field
        label={t("serverPrefs.smtp.auth")}
        type="select"
        name="auth"
        options={[
          { value: "auto", label: t("serverPrefs.smtp.authAuto") },
          { value: "plain", label: "PLAIN" },
          { value: "login", label: "LOGIN" },
          { value: "none", label: t("serverPrefs.smtp.authNone") }
        ]}
        bind:value={form.auth}
      />
      <Field
        label={t("serverPrefs.smtp.user")}
        name="user"
        autocomplete="off"
        disabled={!signsIn}
        bind:value={form.user}
      />
      <Field
        label={t("serverPrefs.smtp.password")}
        type="password"
        name="password"
        autocomplete="new-password"
        disabled={!signsIn}
        saved={passwordSaved && signsIn}
        hint={passwordSaved && signsIn ? t("serverPrefs.smtp.passwordHint") : ""}
        bind:value={form.password}
      />
      <Field
        label={t("serverPrefs.smtp.fromEmail")}
        type="email"
        name="from-email"
        placeholder="noreply@example.com"
        bind:value={form.from_email}
      />
      <Field label={t("serverPrefs.smtp.fromName")} name="from-name" bind:value={form.from_name} />
      <Field
        label={t("serverPrefs.smtp.testTo")}
        type="email"
        name="test-to"
        form="smtp-test"
        hint={t("serverPrefs.smtp.testToHint")}
        bind:value={testTo}
      />
      <p class="note">{t("serverPrefs.smtp.testNote")}</p>
      <div class="actions">
        <Button type="submit" busy={busy === "save"}>{t("common.save")}</Button>
        <Button type="submit" form="smtp-test" kind="small" busy={busy === "test"}>{t("serverPrefs.smtp.test")}</Button>
        {@render actions?.()}
      </div>
      <Result {result} />
    </form>
  </section>
</ServerSettings>
