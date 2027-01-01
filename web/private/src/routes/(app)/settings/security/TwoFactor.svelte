<!--
  The code at sign-in: whether it is on, setting it up, turning it off, and the recovery codes: how
  many are left, new ones, and the new ones on the screen, which is the only time they are shown.
-->
<script lang="ts">
  import { useCurrentUser } from "@/composables/useCurrentUser.svelte";
  import { t } from "@/i18n/index.svelte";
  import type { RecoveryCodes, TwoFactorProof } from "@/models";
  import { apiPost } from "@/services/api";
  import Badge from "@/ui/Badge.svelte";
  import Button from "@/ui/Button.svelte";
  import { toast } from "@/ui/toast.svelte";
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

  let codes = $state<string[]>([]);
  /** Which window asks for both factors */
  let asking = $state<"off" | "codes" | null>(null);

  function show(shown: string[]): void {
    codes = shown;
    codesShown = shown.length > 0;
  }

  async function enabled(recoveryCodes: string[]): Promise<void> {
    show(recoveryCodes);
    onswitched?.();
    await current.loadUserData();
  }

  async function turnOff(proof: TwoFactorProof): Promise<void> {
    await apiPost("/auth/2fa/disable", proof);
    toast(t("twoFactor.turnedOff"));
    onswitched?.();
    await current.loadUserData();
  }

  async function renewCodes(proof: TwoFactorProof): Promise<void> {
    show((await apiPost<RecoveryCodes>("/auth/2fa/recovery-codes", proof)).data.recovery_codes);
    await current.loadUserData();
  }
</script>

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
        {#if user.two_factor}
          <p>{provider ? t("security.askedAfter", { label: provider }) : t("twoFactor.on")}</p>
          <div><Button kind="small" onclick={() => (asking = "off")}>{t("twoFactor.turnOff")}</Button></div>

          <div class="left" data-tone={user.recovery_codes_left <= FEW_CODES ? "yellow" : undefined}>
            <h3>{t("security.codesLeft", { left: user.recovery_codes_left })}</h3>
            <p>{t(user.recovery_codes_left <= FEW_CODES ? "security.fewCodes" : "security.codesHint")}</p>
            <div><Button kind="small" onclick={() => (asking = "codes")}>{t("security.newCodes")}</Button></div>
          </div>
        {:else}
          <p>{t("twoFactor.off")}</p>
          <TwoFactorSetup onenabled={enabled} />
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
    action={turnOff}
    onclose={() => (asking = null)}
  />
{:else if asking === "codes"}
  <ProofDialog
    title={t("security.newCodesTitle")}
    text={t("security.newCodesText")}
    confirm={t("security.newCodes")}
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
</style>
