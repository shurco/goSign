<script lang="ts">
  import { onMount, tick } from "svelte";
  import { goto } from "$app/navigation";
  import { page } from "$app/state";
  import AuthForm from "@/components/auth/AuthForm.svelte";
  import AuthScreen from "@/components/auth/AuthScreen.svelte";
  import Resend from "@/components/auth/Resend.svelte";
  import { authErrorText } from "@/components/auth/errors";
  import { createForm, email, required } from "@/components/auth/form.svelte";
  import { takeSignIn } from "@/components/auth/handoff";
  import { t } from "@/i18n/index.svelte";
  import { ApiError, apiPost } from "@/services/api";
  import Button from "@/ui/Button.svelte";
  import Field from "@/ui/Field.svelte";
  import { openInvitation, pageAfterSignIn } from "@/utils/invitation";

  /** "sent" and "unverified" tell that the address waits for its link */
  type View = "form" | "code" | "unverified" | "sent";

  // Set when the person has just created the account
  const handed = takeSignIn();

  const credentials = createForm(
    { email, password: required("account.passwordRequired") },
    { email: handed?.email ?? openInvitation()?.email, password: handed?.password }
  );
  const second = createForm({
    code: (value) => (/^\d{6}$/.test(value.replace(/\s/g, "")) ? "" : "account.codeInvalid")
  });

  let view = $state<View>("form");
  let busy = $state(false);
  /** False if the server has answered that no email is on its way */
  let sent = $state(true);
  let problem = $state("");
  let note = $state(handed?.note ?? "");
  let codeForm = $state<HTMLElement>();

  async function signIn(): Promise<void> {
    busy = true;
    problem = "";
    try {
      const { data } = await apiPost("/auth/signin", {
        email: credentials.values.email,
        password: credentials.values.password,
        code: second.values.code.replace(/\s/g, "") || undefined
      });

      if (data?.requires_2fa) {
        view = "code";
        await tick();
        codeForm?.querySelector("input")?.focus();
        return;
      }

      if (data?.access_token) {
        localStorage.setItem("access_token", data.access_token);
      }
      if (data?.refresh_token) {
        localStorage.setItem("refresh_token", data.refresh_token);
      }

      await goto(pageAfterSignIn(page.url.searchParams.get("redirect")));
    } catch (error) {
      if (error instanceof ApiError && error.code === "email_not_verified") {
        // The server has sent the link again, unless it says otherwise. Whoever has just signed up
        // expects the email anyway.
        sent = error.data?.sent !== false;
        view = !sent || (view === "form" && !handed) ? "unverified" : "sent";
        return;
      }
      problem = authErrorText(error);
      if (error instanceof ApiError && error.code === "invalid_2fa_code") {
        second.clear("code");
      }
    } finally {
      busy = false;
    }
  }

  async function submit(form: typeof credentials | typeof second, event: SubmitEvent): Promise<void> {
    if ((await form.submit(event)) && !busy) {
      await signIn();
    }
  }

  async function resend(): Promise<void> {
    note = "";
    await signIn();
    if (view === "sent" && !problem) {
      note = t("account.resent");
    }
  }

  function backToForm(): void {
    credentials.clear("password");
    second.clear("code");
    problem = "";
    note = "";
    view = "form";
  }

  onMount(() => {
    if (handed) {
      void signIn();
    }
  });

  const screens = {
    form: { tone: "lilac", title: "auth.signin" },
    code: { tone: "yellow", title: "account.codeTitle" },
    unverified: { tone: "red", title: "account.unverifiedTitle" },
    sent: { tone: "mint", title: "account.checkTitle" }
  } as const;

  const lead = $derived(
    {
      form: undefined,
      code: t("account.codeText"),
      unverified: t(sent ? "account.unverifiedText" : "account.notSentText", { email: credentials.values.email }),
      sent: t("account.checkText", { email: credentials.values.email })
    }[view]
  );

  const steps = $derived(
    view === "unverified" || view === "sent"
      ? [
          { label: t(view === "sent" ? "account.stepAccount" : "account.stepPassword"), state: "done" as const },
          { label: t("account.stepEmail"), state: "next" as const }
        ]
      : undefined
  );
</script>

<AuthScreen
  tone={screens[view].tone}
  title={t(screens[view].title)}
  large={view === "unverified" || view === "sent"}
  {lead}
  status={note}
  error={problem}
  {steps}
>
  {#snippet ask()}
    {#if view === "form"}
      <span>{t("auth.dontHaveAccount")}</span>
      <Button kind="link" href="/auth/signup">{t("auth.createAccount")}</Button>
    {:else if view === "sent"}
      <span>{t("account.alreadyConfirmed")}</span>
      <Button kind="link" onclick={backToForm}>{t("auth.signin")}</Button>
    {/if}
  {/snippet}

  {#if view === "form"}
    <AuthForm onsubmit={(event) => submit(credentials, event)} action={t("auth.signin")} {busy}>
      <Field
        label={t("auth.email")}
        name="email"
        type="email"
        autocomplete="username"
        ink={credentials.good("email")}
        error={credentials.error("email")}
        bind:value={credentials.values.email}
        onblur={() => credentials.blur("email")}
      />
      <Field
        label={t("auth.password")}
        name="password"
        type="password"
        autocomplete="current-password"
        ink={credentials.good("password")}
        error={credentials.error("password")}
        bind:value={credentials.values.password}
        onblur={() => credentials.blur("password")}
      />
    </AuthForm>
  {:else if view === "code"}
    <div bind:this={codeForm}>
      <AuthForm onsubmit={(event) => submit(second, event)} action={t("auth.signin")} {busy}>
        <Field
          label={t("account.codeLabel")}
          name="code"
          autocomplete="one-time-code"
          inputmode="numeric"
          spellcheck={false}
          ink={second.good("code")}
          error={second.error("code")}
          bind:value={second.values.code}
          onblur={() => second.blur("code")}
        />
      </AuthForm>
    </div>
  {/if}

  {#snippet footer()}
    {#if view === "form"}
      <Button kind="small" href="/auth/password/forgot">{t("auth.forgotPassword")}</Button>
      <!-- The button of sign-in with OIDC belongs here, once the server offers it. -->
    {:else if view === "code"}
      <Button kind="small" onclick={backToForm}>{t("account.otherAccount")}</Button>
    {:else if view === "unverified"}
      <Button {busy} onclick={resend}>{t("account.sendNewLink")}</Button>
      <Button kind="small" onclick={backToForm}>{t("common.back")}</Button>
    {:else}
      <Resend onresend={resend} />
      {#if handed}
        <Button kind="small" href="/auth/signup">{t("account.fixAddress")}</Button>
      {/if}
    {/if}
  {/snippet}
</AuthScreen>
