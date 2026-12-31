<script lang="ts">
  import { goto } from "$app/navigation";
  import AuthForm from "@/components/auth/AuthForm.svelte";
  import AuthScreen from "@/components/auth/AuthScreen.svelte";
  import { authErrorText } from "@/components/auth/errors";
  import { createForm, email, newPassword, required, sameAs } from "@/components/auth/form.svelte";
  import { handToSignIn, takeSignIn } from "@/components/auth/handoff";
  import { t } from "@/i18n/index.svelte";
  import { apiPost } from "@/services/api";
  import Button from "@/ui/Button.svelte";
  import Field from "@/ui/Field.svelte";
  import { forgetInvitation, openInvitation } from "@/utils/invitation";

  const form = createForm(
    {
      firstName: required("account.firstNameRequired"),
      lastName: required("account.lastNameRequired"),
      email,
      password: newPassword,
      confirmPassword: sameAs("password")
    },
    { email: openInvitation()?.email }
  );

  let busy = $state(false);
  let problem = $state("");
  /** The invitation has made the address verified: there is nothing to wait for */
  let joined = $state(false);

  async function submit(event: SubmitEvent): Promise<void> {
    if (!(await form.submit(event)) || busy) {
      return;
    }
    busy = true;
    problem = "";

    try {
      const invitation = openInvitation();
      const { data } = await apiPost("/auth/signup", {
        email: form.values.email,
        password: form.values.password,
        first_name: form.values.firstName,
        last_name: form.values.lastName,
        invitation_token: invitation?.token
      });

      // What has become of the invitation. One for another address is still open: the person
      // comes back to it after the sign-in.
      const result: string = data?.invitation ?? "";
      if (result && result !== "invitation_email_mismatch") {
        forgetInvitation();
      }
      if (result === "accepted") {
        joined = true;
        return;
      }

      const notes: Record<string, string> = {
        invitation_email_mismatch: t("invite.signUpMismatch", { email: invitation?.email }),
        invitation_invalid: t("invite.invalid")
      };
      // The sign-in page tells if the address waits for its link, and can have it sent again.
      handToSignIn({ email: form.values.email, password: form.values.password, note: notes[result] ?? "" });
      try {
        await goto("/auth/signin");
      } finally {
        takeSignIn(); // not taken if the sign-in page never mounted: the password must not stay
      }
    } catch (error) {
      problem = authErrorText(error);
    } finally {
      busy = false;
    }
  }
</script>

<AuthScreen
  tone="mint"
  title={t(joined ? "account.readyTitle" : "account.startTitle")}
  large={joined}
  status={joined ? t("invite.signUpAccepted") : ""}
  error={problem}
>
  {#snippet ask()}
    {#if !joined}
      <span>{t("auth.alreadyHaveAccount")}</span>
      <Button kind="link" href="/auth/signin">{t("auth.signin")}</Button>
    {/if}
  {/snippet}

  {#if !joined}
    <AuthForm onsubmit={submit} action={t("auth.createAccount")} {busy}>
      <Field
        label={t("auth.firstName")}
        name="first-name"
        autocomplete="given-name"
        ink={form.good("firstName")}
        error={form.error("firstName")}
        bind:value={form.values.firstName}
        onblur={() => form.blur("firstName")}
      />
      <Field
        label={t("auth.lastName")}
        name="last-name"
        autocomplete="family-name"
        ink={form.good("lastName")}
        error={form.error("lastName")}
        bind:value={form.values.lastName}
        onblur={() => form.blur("lastName")}
      />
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
    {#if joined}
      <Button href="/auth/signin">{t("auth.signin")}</Button>
    {/if}
  {/snippet}
</AuthScreen>
