<script lang="ts">
  import type { createForm } from "@/components/auth/form.svelte";
  import NoPassword from "@/components/settings/NoPassword.svelte";
  import { useCurrentUser } from "@/composables/useCurrentUser.svelte";
  import { t } from "@/i18n/index.svelte";
  import { ApiError, apiPost } from "@/services/api";
  import { errorText } from "@/services/api-errors";
  import Button from "@/ui/Button.svelte";
  import Field from "@/ui/Field.svelte";

  let { form }: { form: ReturnType<typeof createForm<"new_email" | "password">> } = $props();

  const currentUser = useCurrentUser();
  const current = $derived(currentUser.userData?.email ?? "");
  /** An account that the sign-in provider has made has no password to confirm a change with */
  const passwordless = $derived(currentUser.profile?.user.has_password === false);

  let busy = $state(false);
  /** Where the link has gone. The server does not tell it later, so it is known only until a reload. */
  let sentTo = $state("");
  let problem = $state<{ new_email?: string; password?: string; form?: string }>({});

  /** The server has refused for the lack of a password, which the profile did not tell */
  let noPassword = $state(false);

  function explain(error: unknown): typeof problem {
    const code = error instanceof ApiError ? error.code : undefined;
    noPassword = code === "password_not_set";
    switch (code) {
      case "current_password_invalid":
        return { password: errorText(error) };
      // Also the answer to the present address
      case "validation_failed":
        return { new_email: t("prefs.emailInvalid") };
      default:
        return { form: errorText(error) };
    }
  }

  async function submit(event: SubmitEvent): Promise<void> {
    if (!(await form.submit(event)) || busy) {
      return;
    }
    busy = true;
    problem = {};
    noPassword = false;
    sentTo = "";
    const address = form.values.new_email;
    try {
      await apiPost("/users/me/email", { new_email: address, password: form.values.password });
      sentTo = address;
      form.clear("new_email");
      form.clear("password");
    } catch (error) {
      problem = explain(error);
    } finally {
      busy = false;
    }
  }
</script>

<p class="current">{t("prefs.currentEmail", { email: current })}</p>
{#if sentTo}
  <p class="sent" role="status">{t("prefs.emailPending", { email: sentTo, current })}</p>
{/if}

{#if passwordless}
  <NoPassword />
{:else}
  <form novalidate onsubmit={submit}>
    <Field
      label={t("prefs.newEmail")}
      type="email"
      name="new-email"
      autocomplete="off"
      maxlength={255}
      bind:value={form.values.new_email}
      error={form.error("new_email") || problem.new_email}
      onblur={() => form.blur("new_email")}
    />
    <Field
      label={t("auth.password")}
      type="password"
      name="password"
      autocomplete="current-password"
      maxlength={128}
      bind:value={form.values.password}
      error={form.error("password") || problem.password}
    />
    {#if problem.form}
      <p class="problem" role="alert">{problem.form}</p>
    {/if}
    {#if noPassword}
      <div><Button kind="link" href="/auth/password/forgot">{t("prefs.setPassword")}</Button></div>
    {/if}
    <div><Button type="submit" {busy}>{t("prefs.changeEmail")}</Button></div>
  </form>
{/if}

<style>
  form {
    display: grid;
    gap: 14px;
    max-width: 520px;
  }
  .current,
  .sent {
    margin: 0 0 12px;
    max-width: 60ch;
    overflow-wrap: anywhere;
  }
  .sent {
    font-weight: 600;
  }
  .problem {
    margin: 0;
    font-weight: 600;
    color: var(--error);
  }
</style>
