<!--
  Sign-in and security on one page: the code at sign-in with its recovery codes, the password, the
  linked sign-in provider and the sessions.
-->
<script lang="ts">
  import { createForm, newPassword, required, sameAs } from "@/components/auth/form.svelte";
  import LeaveGuard from "@/components/settings/LeaveGuard.svelte";
  import NoPassword from "@/components/settings/NoPassword.svelte";
  import { useCurrentUser } from "@/composables/useCurrentUser.svelte";
  import { t } from "@/i18n/index.svelte";
  import { ApiError, apiPost } from "@/services/api";
  import { errorText } from "@/services/api-errors";
  import Badge from "@/ui/Badge.svelte";
  import Button from "@/ui/Button.svelte";
  import Field from "@/ui/Field.svelte";
  import { toast } from "@/ui/toast.svelte";
  import Sessions from "./Sessions.svelte";
  import TwoFactor from "./TwoFactor.svelte";

  const current = useCurrentUser();
  // The server leaves `oidc` out while the account has no link to a sign-in provider
  const oidc = $derived(current.profile?.user.oidc);
  /** An account that the sign-in provider has made has no password to change */
  const passwordless = $derived(current.profile?.user.has_password === false);
  let sessions: Sessions;

  const form = createForm({
    current_password: required("account.passwordRequired"),
    new_password: newPassword,
    repeat: sameAs("new_password")
  });

  let busy = $state(false);
  let wrongPassword = $state("");
  let problem = $state("");
  /** The server has refused for the lack of a password, which the profile did not tell */
  let noPassword = $state(false);
  /** Recovery codes are on the screen: they are shown once */
  let codesShown = $state(false);

  async function submit(event: SubmitEvent): Promise<void> {
    if (!(await form.submit(event)) || busy) {
      return;
    }
    busy = true;
    wrongPassword = problem = "";
    noPassword = false;
    try {
      const { current_password, new_password } = form.values;
      await apiPost("/users/me/password", { current_password, new_password });
      form.clear("current_password");
      form.clear("new_password");
      form.clear("repeat");
      toast(t("prefs.passwordChanged"));
      void sessions.reload();
    } catch (error) {
      const code = error instanceof ApiError ? error.code : undefined;
      if (code === "current_password_invalid") {
        wrongPassword = errorText(error);
      } else {
        problem = errorText(error);
        noPassword = code === "password_not_set";
      }
    } finally {
      busy = false;
    }
  }
</script>

<!-- A password manager fills the current password by itself: that is not input -->
<LeaveGuard dirty={codesShown || !!(form.values.new_password || form.values.repeat)} />

<TwoFactor bind:codesShown provider={oidc?.label} onswitched={() => sessions.reload()} />

<section>
  <h2>{t("auth.password")}</h2>
  {#if passwordless}
    <NoPassword />
  {:else}
    <form novalidate onsubmit={submit}>
      <Field
        label={t("prefs.currentPassword")}
        type="password"
        name="current-password"
        autocomplete="current-password"
        maxlength={128}
        bind:value={form.values.current_password}
        error={form.error("current_password") || wrongPassword}
      />
      <Field
        label={t("account.newPasswordLabel")}
        type="password"
        name="new-password"
        autocomplete="new-password"
        bind:value={form.values.new_password}
        error={form.error("new_password")}
        onblur={() => form.blur("new_password")}
      />
      <Field
        label={t("prefs.repeatPassword")}
        type="password"
        name="repeat-password"
        autocomplete="new-password"
        bind:value={form.values.repeat}
        error={form.error("repeat")}
        onblur={() => form.blur("repeat")}
      />
      {#if problem}
        <p class="problem" role="alert">{problem}</p>
      {/if}
      {#if noPassword}
        <div><Button kind="link" href="/auth/password/forgot">{t("prefs.setPassword")}</Button></div>
      {/if}
      <p>{t("prefs.endsSessions")}</p>
      <div><Button type="submit" {busy}>{t("prefs.changePassword")}</Button></div>
    </form>
  {/if}
</section>

{#if oidc}
  <section>
    <h2>{t("security.providerTitle", { label: oidc.label })}</h2>
    <p><Badge tone="mint">{t("security.linked")}</Badge></p>
    <p class="linked">{t("security.linkedText", { email: oidc.email, label: oidc.label })}</p>
  </section>
{/if}

<Sessions bind:this={sessions} />

<style>
  form {
    display: grid;
    gap: 14px;
    max-width: 520px;
  }
  p {
    margin: 0;
  }
  .linked {
    margin-top: 10px;
    overflow-wrap: anywhere;
  }
  .problem {
    font-weight: 600;
    color: var(--error);
  }
</style>
