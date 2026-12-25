<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import { useCurrentUser } from "@/composables/useCurrentUser.svelte";
  import { ApiError, apiPost, refusalText } from "@/services/api";
  import Alert from "@/components/ui/Alert.svelte";
  import Button from "@/components/ui/Button.svelte";
  import FormControl from "@/components/ui/FormControl.svelte";
  import Input from "@/components/ui/Input.svelte";

  const user = useCurrentUser();

  let newEmail = $state("");
  let password = $state("");
  let isSending = $state(false);
  /** Where the link has gone. */
  let sentTo = $state("");
  let errors = $state<{ email?: string; password?: string; form?: string }>({});

  function problems(error: unknown): typeof errors {
    if (!(error instanceof ApiError)) {
      return { form: t("errors.network") };
    }
    switch (error.code) {
      case "current_password_invalid":
        return { password: t("settings.changeEmailWrongPassword") };
      case "password_not_set":
        return { password: t("settings.changeEmailNoPassword") };
      case "validation_failed":
        return { email: t("settings.changeEmailInvalid") };
      case "email_not_configured":
        return { form: t("settings.changeEmailNotConfigured") };
      default:
        return { form: refusalText(error, t("errors.generic")) };
    }
  }

  async function submit(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    isSending = true;
    errors = {};
    sentTo = "";
    try {
      await apiPost("/users/me/email", { new_email: newEmail, password });
      sentTo = newEmail;
      newEmail = "";
      password = "";
    } catch (error) {
      console.error("Failed to ask for another email:", error);
      errors = problems(error);
    } finally {
      isSending = false;
    }
  }
</script>

<form class="max-w-md space-y-4" onsubmit={submit}>
  {#if sentTo}
    <Alert variant="success">{t("settings.changeEmailSent", { email: sentTo })}</Alert>
  {:else if errors.form}
    <Alert variant="error">{errors.form}</Alert>
  {/if}
  <FormControl
    label={t("settings.newEmail")}
    error={errors.email}
    hint={user.userData ? t("settings.currentEmail", { email: user.userData.email }) : ""}
  >
    <Input
      bind:value={newEmail}
      type="email"
      name="new-email"
      autocomplete="email"
      aria-label={t("settings.newEmail")}
      error={!!errors.email}
      required
      maxlength={255}
    />
  </FormControl>
  <FormControl label={t("settings.password")} error={errors.password}>
    <Input
      bind:value={password}
      type="password"
      name="password"
      autocomplete="current-password"
      aria-label={t("settings.password")}
      error={!!errors.password}
      required
      maxlength={128}
    />
  </FormControl>
  <Button type="submit" loading={isSending}>{t("settings.changeEmail")}</Button>
</form>
