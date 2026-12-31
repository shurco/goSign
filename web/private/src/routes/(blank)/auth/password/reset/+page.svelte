<script lang="ts">
  import { goto } from "$app/navigation";
  import AuthForm from "@/components/auth/AuthForm.svelte";
  import AuthScreen from "@/components/auth/AuthScreen.svelte";
  import { authErrorText } from "@/components/auth/errors";
  import { createForm, newPassword, sameAs } from "@/components/auth/form.svelte";
  import { t } from "@/i18n/index.svelte";
  import { ApiError, apiPost } from "@/services/api";
  import Button from "@/ui/Button.svelte";
  import Field from "@/ui/Field.svelte";
  import { takeFragment } from "@/utils/fragment";

  type View = "form" | "incomplete" | "expired" | "done";

  const token = takeFragment().get("token") ?? "";
  const form = createForm({ password: newPassword, confirmPassword: sameAs("password") });

  let view = $state<View>(token ? "form" : "incomplete");
  let busy = $state(false);
  let problem = $state("");

  async function submit(event: SubmitEvent): Promise<void> {
    if (!(await form.submit(event)) || busy) {
      return;
    }
    busy = true;
    problem = "";
    try {
      await apiPost("/auth/password/reset", { token, new_password: form.values.password });
      view = "done";
    } catch (error) {
      const code = error instanceof ApiError ? error.code : undefined;
      if (code === "token_invalid") {
        view = "expired";
      } else if (code === "validation_failed") {
        view = "incomplete"; // the password is checked above, so the token is broken
      } else {
        problem = authErrorText(error);
      }
    } finally {
      busy = false;
    }
  }

  const screens = {
    form: { tone: "lilac", title: "account.newPasswordTitle" },
    incomplete: { tone: "red", title: "account.newPasswordTitle" },
    expired: { tone: "red", title: "account.linkExpiredTitle" },
    done: { tone: "mint", title: "account.passwordChangedTitle" }
  } as const;

  const broken = $derived(view === "incomplete" || view === "expired");
</script>

<!-- Another link pasted into this tab changes only the fragment, and the page would not notice. -->
<svelte:window onhashchange={() => window.location.reload()} />

<AuthScreen
  tone={screens[view].tone}
  title={t(screens[view].title)}
  large
  status={view === "done" ? t("account.passwordChangedText") : ""}
  error={broken ? t(view === "expired" ? "auth.linkInvalid" : "auth.linkIncomplete") : problem}
  steps={view === "done" || view === "expired"
    ? [
        { label: t("account.stepRequest"), state: "done" },
        { label: t("account.stepNewPassword"), state: view === "done" ? "done" : "next" }
      ]
    : undefined}
>
  {#if view === "form"}
    <AuthForm onsubmit={submit} action={t("common.save")} {busy}>
      <Field
        label={t("account.newPasswordLabel")}
        name="password"
        type="password"
        autocomplete="new-password"
        ink={form.good("password")}
        error={form.error("password")}
        bind:value={form.values.password}
        onblur={() => form.blur("password")}
      />
      <Field
        label={t("auth.confirmPassword")}
        name="confirm-password"
        type="password"
        autocomplete="new-password"
        ink={form.good("confirmPassword")}
        error={form.error("confirmPassword")}
        bind:value={form.values.confirmPassword}
        onblur={() => form.blur("confirmPassword")}
      />
    </AuthForm>
  {/if}

  {#snippet footer()}
    {#if view === "done"}
      <Button onclick={() => goto("/auth/signin")}>{t("auth.signin")}</Button>
    {:else if broken}
      <Button onclick={() => goto("/auth/password/forgot")}>{t("account.sendNewLink")}</Button>
    {/if}
  {/snippet}
</AuthScreen>
