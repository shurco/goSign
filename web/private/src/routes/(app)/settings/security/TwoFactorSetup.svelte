<!--
  Setting up the authenticator app, in place on the page: the password, then the QR code with the
  key and the first code of the app.
-->
<script lang="ts">
  import { createForm } from "@/components/auth/form.svelte";
  import { t } from "@/i18n/index.svelte";
  import type { TwoFactorSetupResponse } from "@/models";
  import { ApiError, apiPost } from "@/services/api";
  import { errorText } from "@/services/api-errors";
  import Button from "@/ui/Button.svelte";
  import Field from "@/ui/Field.svelte";
  import { copyText } from "@/utils/copy";

  interface Props {
    /** Stands in for the password of an account without one */
    confirmation: string;
    onenabled: (recoveryCodes: string[]) => Promise<void>;
    onfailed: (error: unknown) => void;
  }

  let { confirmation, onenabled, onfailed }: Props = $props();

  /** The secret that waits for its first code */
  let setup = $state<TwoFactorSetupResponse | null>(null);
  let busy = $state(false);
  let problem = $state("");

  const form = createForm({
    password: (value) => (confirmation || value ? "" : "account.passwordRequired"),
    code: (value) => (!setup || value.trim() ? "" : "twoFactor.codeRequired")
  });

  function cancel(): void {
    form.clear("password");
    form.clear("code");
    setup = null;
    problem = "";
  }

  async function submit(event: SubmitEvent): Promise<void> {
    if (!(await form.submit(event)) || busy) {
      return;
    }
    busy = true;
    problem = "";
    const proof = confirmation ? { confirmation } : { password: form.values.password };
    try {
      if (setup) {
        const code = form.values.code.replace(/\s/g, "");
        const { data } = await apiPost("/auth/2fa/enable", { ...proof, code });
        await onenabled(data.recovery_codes);
      } else {
        setup = (await apiPost<TwoFactorSetupResponse>("/auth/2fa/setup", proof)).data;
      }
    } catch (error) {
      problem = errorText(error);
      if (error instanceof ApiError && error.code === "invalid_2fa_code") {
        form.clear("code");
      }
      onfailed(error);
    } finally {
      busy = false;
    }
  }
</script>

<form novalidate onsubmit={submit}>
  {#if setup}
    <div class="scan">
      <p>{t("twoFactor.scan")}</p>
      <img src={setup.qr_code} alt={t("twoFactor.qrAlt")} width="200" height="200" />
      <p>{t("twoFactor.manual")} <code>{setup.secret}</code></p>
      <div><Button kind="link" onclick={() => copyText(setup!.secret)}>{t("twoFactor.copyKey")}</Button></div>
    </div>
  {/if}
  <div class="proof">
    {#if setup}
      <Field
        label={t("twoFactor.appCode")}
        name="two-factor-code"
        autocomplete="one-time-code"
        inputmode="numeric"
        spellcheck={false}
        maxlength={32}
        bind:value={form.values.code}
        error={form.error("code")}
      />
    {:else if !confirmation}
      <Field
        label={t("prefs.currentPassword")}
        type="password"
        name="two-factor-password"
        autocomplete="current-password"
        maxlength={128}
        bind:value={form.values.password}
        error={form.error("password")}
      />
    {/if}
    {#if problem}
      <p class="problem" role="alert">{problem}</p>
    {/if}
    {#if setup}
      <p>{t("twoFactor.endsSessions")}</p>
    {/if}
    <div class="actions">
      <Button type="submit" {busy}>{t(setup ? "twoFactor.turnOn" : "twoFactor.setUp")}</Button>
      {#if setup}
        <Button kind="small" onclick={cancel}>{t("common.cancel")}</Button>
      {/if}
    </div>
  </div>
</form>

<style>
  form {
    display: flex;
    flex-wrap: wrap;
    align-items: start;
    gap: 14px 32px;
  }
  .scan,
  .proof {
    display: grid;
    flex: 1 1 260px;
    gap: 14px;
    max-width: 520px;
    min-width: 0;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px;
  }
  p {
    margin: 0;
  }
  img {
    border-radius: 10px;
  }
  code {
    font-family: ui-monospace, monospace;
    overflow-wrap: anywhere;
  }
  .problem {
    font-weight: 600;
    color: var(--error);
  }
</style>
