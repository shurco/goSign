<!--
  The code at sign-in: setting up the authenticator app with the QR code, the recovery codes, which
  are shown once, and turning it off.
-->
<script lang="ts">
  import { createForm, required } from "@/components/auth/form.svelte";
  import { useCurrentUser } from "@/composables/useCurrentUser.svelte";
  import { t } from "@/i18n/index.svelte";
  import type { TwoFactorSetupResponse } from "@/models";
  import { ApiError, apiPost } from "@/services/api";
  import { errorText } from "@/services/api-errors";
  import Button from "@/ui/Button.svelte";
  import Field from "@/ui/Field.svelte";
  import { toast } from "@/ui/toast.svelte";
  import { copyText } from "@/utils/copy";
  import { save } from "@/utils/file";

  let { codesShown = $bindable(false) }: { codesShown?: boolean } = $props();

  const current = useCurrentUser();
  /** Undefined until the profile is here */
  const enabled = $derived(current.profile?.user.two_factor);

  /** The secret that waits for its first code */
  let setup = $state<TwoFactorSetupResponse | null>(null);
  let codes = $state<string[]>([]);
  let busy = $state(false);
  let problem = $state("");

  // The setup asks for the password first and for the code with the QR; turning off asks for both
  const form = createForm({
    password: required("account.passwordRequired"),
    code: (value) => (!(enabled || setup) || value.trim() ? "" : "twoFactor.codeRequired")
  });

  function reset(): void {
    form.clear("password");
    form.clear("code");
    setup = null;
    problem = "";
  }

  function show(shown: string[]): void {
    codes = shown;
    codesShown = shown.length > 0;
  }

  async function submit(event: SubmitEvent): Promise<void> {
    if (!(await form.submit(event)) || busy) {
      return;
    }
    busy = true;
    problem = "";
    const password = form.values.password;
    const code = form.values.code.replace(/\s/g, "");
    try {
      if (enabled) {
        await apiPost("/auth/2fa/disable", { password, code });
        reset();
        toast(t("twoFactor.turnedOff"));
        await current.loadUserData();
      } else if (setup) {
        const { data } = await apiPost("/auth/2fa/enable", { password, code });
        reset();
        show(data.recovery_codes);
        await current.loadUserData();
      } else {
        setup = (await apiPost<TwoFactorSetupResponse>("/auth/2fa/setup", { password })).data;
      }
    } catch (error) {
      problem = errorText(error);
      if (error instanceof ApiError && error.code === "invalid_2fa_code") {
        form.clear("code");
      }
    } finally {
      busy = false;
    }
  }

  function download(): void {
    save(new Blob([codes.join("\n") + "\n"], { type: "text/plain" }), "gosign-recovery-codes.txt");
  }
</script>

{#if codes.length || enabled !== undefined}
  <section>
    <h2>{t("twoFactor.title")}</h2>

    {#if codes.length}
      <div class="stack">
        <h3>{t("twoFactor.codesTitle")}</h3>
        <p>{t("twoFactor.codesText")}</p>
        <ul>
          {#each codes as code (code)}
            <li><code>{code}</code></li>
          {/each}
        </ul>
        <div class="actions">
          <Button kind="small" onclick={() => copyText(codes.join("\n"))}>{t("twoFactor.copy")}</Button>
          <Button kind="small" onclick={download}>{t("twoFactor.download")}</Button>
          <Button onclick={() => show([])}>{t("twoFactor.done")}</Button>
        </div>
      </div>
    {:else}
      <form class="stack" novalidate onsubmit={submit}>
        <p>{t(enabled ? "twoFactor.on" : "twoFactor.off")}</p>

        {#if setup}
          <p>{t("twoFactor.scan")}</p>
          <img src={setup.qr_code} alt={t("twoFactor.qrAlt")} width="200" height="200" />
          <p>{t("twoFactor.manual")} <code>{setup.secret}</code></p>
          <div><Button kind="link" onclick={() => copyText(setup!.secret)}>{t("twoFactor.copyKey")}</Button></div>
        {:else}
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
        {#if enabled || setup}
          <Field
            label={t(enabled ? "twoFactor.appOrRecovery" : "twoFactor.appCode")}
            name="two-factor-code"
            autocomplete="one-time-code"
            inputmode={enabled ? "text" : "numeric"}
            spellcheck={false}
            maxlength={32}
            bind:value={form.values.code}
            error={form.error("code")}
          />
        {/if}
        {#if problem}
          <p class="problem" role="alert">{problem}</p>
        {/if}
        {#if enabled || setup}
          <p>{t("twoFactor.endsSessions")}</p>
        {/if}
        <div class="actions">
          <Button type="submit" {busy}>
            {t(enabled ? "twoFactor.turnOff" : setup ? "twoFactor.turnOn" : "twoFactor.setUp")}
          </Button>
          {#if setup}
            <Button kind="small" onclick={reset}>{t("common.cancel")}</Button>
          {/if}
        </div>
      </form>
    {/if}
  </section>
{/if}

<style>
  .stack {
    display: grid;
    gap: 14px;
    max-width: 520px;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px;
  }
  p,
  h3 {
    margin: 0;
  }
  img {
    border-radius: 10px;
  }
  code {
    font-family: ui-monospace, monospace;
    overflow-wrap: anywhere;
  }
  ul {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(140px, 1fr));
    gap: 6px 18px;
    margin: 0;
    padding: 0;
    list-style: none;
    font-size: 18px;
  }
  .problem {
    font-weight: 600;
    color: var(--error);
  }
</style>
