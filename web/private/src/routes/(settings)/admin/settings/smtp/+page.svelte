<script lang="ts">
  import { onMount } from "svelte";
  import { ApiError, apiGet, apiPost, apiPut } from "@/services/api";
  import { t } from "@/i18n/index.svelte";
  import FormControl from "@/components/ui/FormControl.svelte";
  import Input from "@/components/ui/Input.svelte";
  import Select from "@/components/ui/Select.svelte";
  import Button from "@/components/ui/Button.svelte";
  import SettingsForm, { type LoadState } from "../SettingsForm.svelte";

  let loadState = $state<LoadState>("loading");
  let smtpSettings = $state({
    host: "",
    port: "587",
    encryption: "starttls",
    auth: "plain",
    username: "",
    password: "",
    password_set: false,
    from_email: "",
    from_name: "goSign",
    provider: "smtp"
  });
  let testTo = $state("");
  let testing = $state(false);

  onMount(async () => {
    await loadSettings();
  });

  async function loadSettings(): Promise<void> {
    try {
      const data = await apiGet("/server/settings");
      const settings = data.data || data;
      if (settings.email) {
        smtpSettings = {
          provider: settings.email.provider || "smtp",
          host: settings.email.smtp_host || "",
          port: String(settings.email.smtp_port || "587"),
          encryption: settings.email.smtp_tls || "starttls",
          auth: settings.email.smtp_auth || "plain",
          username: settings.email.smtp_user || "",
          password: "",
          password_set: !!settings.email.smtp_pass_set,
          from_email: settings.email.from_email || "",
          from_name: settings.email.from_name || "goSign"
        };
      }
      loadState = "loaded";
    } catch (error) {
      loadState = "failed";
      if (!window.location.pathname.includes("/auth/") && !window.location.pathname.includes("/signin")) {
        console.error("Failed to load settings:", error);
      }
    }
  }

  /** The fields in the format of the API. */
  function smtpPayload() {
    return {
      smtp_host: smtpSettings.host,
      smtp_port: smtpSettings.port,
      smtp_tls: smtpSettings.encryption,
      smtp_auth: smtpSettings.auth,
      smtp_user: smtpSettings.username,
      smtp_pass: smtpSettings.password,
      from_email: smtpSettings.from_email,
      from_name: smtpSettings.from_name
    };
  }

  async function saveSmtp(): Promise<void> {
    try {
      await apiPut("/server/settings/email", { provider: smtpSettings.provider, ...smtpPayload() });
      await loadSettings();
      alert(t("settings.smtpSaved"));
    } catch (error) {
      console.error("Failed to save SMTP settings:", error);
      alert(errorText(error, t("settings.smtpSaveError")));
    }
  }

  async function sendTest(): Promise<void> {
    testing = true;
    try {
      const answer = await apiPost("/server/settings/email/test", { ...smtpPayload(), to_email: testTo });
      alert(t("settings.testEmailSent", { to: answer.data.to }));
    } catch (error) {
      console.error("Failed to send a test email:", error);
      alert(errorText(error, t("settings.testEmailIncomplete")));
    } finally {
      testing = false;
    }
  }

  /** What to tell about an error; `refused` is for fields that the server does not accept. */
  function errorText(error: unknown, refused: string): string {
    if (!(error instanceof ApiError)) {
      return t("errors.network");
    }
    switch (error.code) {
      case "smtp_auth_insecure":
        return t("settings.smtpAuthInsecure");
      case "smtp_password_required":
        return t("settings.smtpPasswordRequired");
      case "smtp_failed":
        return t(`settings.smtpStage.${error.data.stage}`, { answer: error.data.error });
      case "validation_failed":
        return `${refused} (${error.message})`;
      default:
        return error.message;
    }
  }
</script>

<SettingsForm {loadState}>
  <div class="space-y-4">
    <FormControl label={t("settings.smtpHost")}>
      <Input bind:value={smtpSettings.host} type="text" placeholder="smtp.gmail.com" />
    </FormControl>

    <div class="grid grid-cols-2 gap-4">
      <FormControl label={t("settings.port")}>
        <Input bind:value={smtpSettings.port} type="number" placeholder="587" />
      </FormControl>

      <FormControl label={t("settings.encryption")}>
        <Select bind:value={smtpSettings.encryption}>
          <option value="starttls">{t("settings.starttls")}</option>
          <option value="tls">{t("settings.tls")}</option>
          <option value="none">{t("settings.none")}</option>
        </Select>
      </FormControl>
    </div>

    <FormControl label={t("settings.smtpAuth")}>
      <Select bind:value={smtpSettings.auth}>
        <option value="auto">{t("settings.smtpAuthAuto")}</option>
        <option value="plain">PLAIN</option>
        <option value="login">LOGIN</option>
        <option value="none">{t("settings.smtpAuthNone")}</option>
      </Select>
    </FormControl>

    <FormControl label={t("settings.username")}>
      <Input bind:value={smtpSettings.username} type="text" disabled={smtpSettings.auth === "none"} />
    </FormControl>

    <FormControl
      label={t("settings.password")}
      hint={smtpSettings.password_set && smtpSettings.auth !== "none" ? t("settings.smtpPasswordSaved") : ""}
    >
      <Input
        bind:value={smtpSettings.password}
        type="password"
        autocomplete="new-password"
        disabled={smtpSettings.auth === "none"}
      />
    </FormControl>

    <FormControl label={t("settings.fromEmail")}>
      <Input bind:value={smtpSettings.from_email} type="email" placeholder="noreply@example.com" />
    </FormControl>

    <FormControl label={t("settings.testEmailTo")} hint={t("settings.testEmailToHint")}>
      <Input bind:value={testTo} type="email" />
    </FormControl>

    <div class="flex justify-end gap-3 pt-4">
      <Button variant="ghost" loading={testing} onclick={sendTest}>{t("settings.testEmail")}</Button>
      <Button variant="primary" onclick={saveSmtp}>{t("common.save")}</Button>
    </div>
  </div>
</SettingsForm>
