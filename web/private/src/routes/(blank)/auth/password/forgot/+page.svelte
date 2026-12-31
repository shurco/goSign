<script lang="ts">
  import AuthForm from "@/components/auth/AuthForm.svelte";
  import AuthScreen from "@/components/auth/AuthScreen.svelte";
  import Resend from "@/components/auth/Resend.svelte";
  import { authErrorText } from "@/components/auth/errors";
  import { createForm, email } from "@/components/auth/form.svelte";
  import { t } from "@/i18n/index.svelte";
  import { apiPost } from "@/services/api";
  import Button from "@/ui/Button.svelte";
  import Field from "@/ui/Field.svelte";

  const form = createForm({ email });

  let sent = $state(false);
  let busy = $state(false);
  let problem = $state("");
  let note = $state("");

  /** The answer is the same for every address, so the page tells the same about each. */
  async function send(): Promise<void> {
    busy = true;
    problem = "";
    note = "";
    try {
      await apiPost("/auth/password/forgot", { email: form.values.email });
      note = sent ? t("account.resent") : "";
      sent = true;
    } catch (error) {
      problem = authErrorText(error);
    } finally {
      busy = false;
    }
  }

  async function submit(event: SubmitEvent): Promise<void> {
    if ((await form.submit(event)) && !busy) {
      await send();
    }
  }
</script>

<AuthScreen
  tone="yellow"
  title={t(sent ? "account.sentTitle" : "auth.forgotPassword")}
  large
  lead={sent ? t("account.sentText", { email: form.values.email }) : undefined}
  status={note}
  error={problem}
  steps={sent
    ? [
        { label: t("account.stepRequest"), state: "done" },
        { label: t("account.stepNewPassword"), state: "next" }
      ]
    : undefined}
>
  {#if !sent}
    <AuthForm onsubmit={submit} action={t("account.sendLink")} {busy}>
      <Field
        label={t("auth.email")}
        name="email"
        type="email"
        autocomplete="email"
        ink={form.good("email")}
        error={form.error("email")}
        bind:value={form.values.email}
        onblur={() => form.blur("email")}
      />
    </AuthForm>
  {/if}

  {#snippet footer()}
    {#if sent}
      <Resend onresend={send} />
    {/if}
    <Button kind="small" href="/auth/signin">{t("account.backToSignIn")}</Button>
  {/snippet}
</AuthScreen>
