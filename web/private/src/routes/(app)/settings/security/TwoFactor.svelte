<!--
  The code at sign-in: whether it is on, setting it up, turning it off, and the recovery codes: how
  many are left, new ones, and the new ones on the screen, which is the only time they are shown.
  An account without a password confirms who it is through the sign-in provider before a change.
-->
<script lang="ts">
  import { useCurrentUser } from "@/composables/useCurrentUser.svelte";
  import { t } from "@/i18n/index.svelte";
  import type { RecoveryCodes, TwoFactorProof } from "@/models";
  import { ApiError, apiPost } from "@/services/api";
  import { errorText } from "@/services/api-errors";
  import Badge from "@/ui/Badge.svelte";
  import Button from "@/ui/Button.svelte";
  import { toast } from "@/ui/toast.svelte";
  import { takeFragment } from "@/utils/fragment";
  import { confirmWithProvider, requestNumber } from "@/utils/oidc";
  import NewCodes from "./NewCodes.svelte";
  import ProofDialog from "./ProofDialog.svelte";
  import TwoFactorSetup from "./TwoFactorSetup.svelte";

  /** With so few codes left the page asks to make new ones */
  const FEW_CODES = 3;

  interface Props {
    codesShown?: boolean;
    /** Name of the sign-in provider that the account is linked to */
    provider?: string;
    /** 2FA is on or off now: the other sessions have ended */
    onswitched?: () => void;
  }

  let { codesShown = $bindable(false), provider, onswitched }: Props = $props();

  const current = useCurrentUser();
  /** Undefined until the profile is here */
  const user = $derived(current.profile?.user);
  const passwordless = $derived(user?.has_password === false);

  // The way back from the provider has put its answer after the "#"
  const returned = takeFragment();
  /** The proof that stands in for the password: it works for one change */
  let confirmation = $state(returned.get("oidc") ?? "");
  /** Empty for an account with a password, which is asked for it */
  const proven = $derived(passwordless ? confirmation : "");
  /** An account without a password has to confirm before a change */
  const unconfirmed = $derived(passwordless && !confirmation);
  const refused = returned.get("error");
  /** The provider cannot confirm anybody: only a password is a way to a change */
  const silent = refused === "no_auth_time";
  let problem = $state(
    refused ? t(silent ? "oidc.confirmNoTime" : "oidc.confirmFailed", { request: requestNumber(returned) ?? "" }) : ""
  );

  let codes = $state<string[]>([]);
  /** Which window asks for both factors */
  let asking = $state<"off" | "codes" | null>(null);

  function show(shown: string[]): void {
    codes = shown;
    codesShown = shown.length > 0;
  }

  /** A confirmation expires: then ask for a new one and say why */
  function expired(error: unknown): void {
    if (error instanceof ApiError && error.code === "oidc_confirm_expired") {
      confirmation = "";
      asking = null;
      problem = errorText(error);
    }
  }

  /** A change of 2FA that both factors prove */
  async function change(path: string, proof: TwoFactorProof) {
    try {
      return await apiPost<RecoveryCodes>(path, proof);
    } catch (error) {
      expired(error);
      throw error;
    }
  }

  async function enabled(recoveryCodes: string[]): Promise<void> {
    show(recoveryCodes);
    onswitched?.();
    await current.loadUserData();
    confirmation = "";
  }

  async function turnOff(proof: TwoFactorProof): Promise<void> {
    await change("/auth/2fa/disable", proof);
    toast(t("twoFactor.turnedOff"));
    onswitched?.();
    await current.loadUserData();
    confirmation = "";
  }

  async function renewCodes(proof: TwoFactorProof): Promise<void> {
    show((await change("/auth/2fa/recovery-codes", proof)).data.recovery_codes);
    await current.loadUserData();
    confirmation = "";
  }
</script>

{#snippet confirm()}
  {#if provider && !silent}
    <p>{t("oidc.confirmText", { label: provider })}</p>
    <div><Button onclick={confirmWithProvider}>{t("oidc.confirm", { label: provider })}</Button></div>
  {:else}
    <div><Button kind="link" href="/auth/password/forgot">{t("prefs.setPassword")}</Button></div>
  {/if}
{/snippet}

{#if codes.length || user}
  <section>
    <h2>{t("twoFactor.title")}</h2>

    {#if codes.length}
      <NewCodes {codes} ondone={() => show([])} />
    {:else if user}
      <div class="state">
        <p>
          <Badge tone={user.two_factor ? "mint" : undefined}>
            {t(user.two_factor ? "security.on" : "security.off")}
          </Badge>
        </p>
        {#if problem}
          <p class="problem" role="alert">{problem}</p>
        {/if}
        {#if user.two_factor}
          <p>{provider ? t("security.askedAfter", { label: provider }) : t("twoFactor.on")}</p>
          {#if !unconfirmed}
            <div><Button kind="small" onclick={() => (asking = "off")}>{t("twoFactor.turnOff")}</Button></div>
          {/if}

          <div class="left" data-tone={user.recovery_codes_left <= FEW_CODES ? "yellow" : undefined}>
            <h3>{t("security.codesLeft", { left: user.recovery_codes_left })}</h3>
            <p>{t(user.recovery_codes_left <= FEW_CODES ? "security.fewCodes" : "security.codesHint")}</p>
            {#if !unconfirmed}
              <div><Button kind="small" onclick={() => (asking = "codes")}>{t("security.newCodes")}</Button></div>
            {/if}
          </div>
          {#if unconfirmed}
            {@render confirm()}
          {/if}
        {:else}
          {#if !passwordless}
            <p>{t("twoFactor.off")}</p>
          {/if}
          {#if unconfirmed}
            {@render confirm()}
          {:else}
            <TwoFactorSetup confirmation={proven} onenabled={enabled} onfailed={expired} />
          {/if}
        {/if}
      </div>
    {/if}
  </section>
{/if}

<!-- Outside of what depends on the profile: the window must stay until its request is done -->
{#if asking === "off"}
  <ProofDialog
    title={t("security.turnOffTitle")}
    text={t("twoFactor.endsSessions")}
    confirm={t("twoFactor.turnOff")}
    danger
    confirmation={proven}
    action={turnOff}
    onclose={() => (asking = null)}
  />
{:else if asking === "codes"}
  <ProofDialog
    title={t("security.newCodesTitle")}
    text={t("security.newCodesText")}
    confirm={t("security.newCodes")}
    confirmation={proven}
    action={renewCodes}
    onclose={() => (asking = null)}
  />
{/if}

<style>
  .state {
    display: grid;
    gap: 14px;
  }
  .left {
    display: grid;
    gap: 8px;
    max-width: 520px;
  }
  .left[data-tone] {
    padding: 16px;
    border-radius: 16px;
    color: var(--text);
    background: var(--band);
  }
  p,
  h3 {
    margin: 0;
  }
  h3 {
    font-size: 22px;
  }
  .problem {
    font-weight: 600;
    color: var(--error);
  }
</style>
