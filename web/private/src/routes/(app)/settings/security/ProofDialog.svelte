<!--
  Both factors before a change of the second one: the password and a code of the app or a recovery
  code. An account without a password has confirmed through the sign-in provider and types the code
  only. It is on the page only while it asks.
-->
<script lang="ts">
  import { createForm, required } from "@/components/auth/form.svelte";
  import { t } from "@/i18n/index.svelte";
  import type { TwoFactorProof } from "@/models";
  import { ApiError } from "@/services/api";
  import { errorText } from "@/services/api-errors";
  import Dialog from "@/ui/Dialog.svelte";
  import Field from "@/ui/Field.svelte";

  interface Props {
    title: string;
    /** What happens after the confirmation */
    text: string;
    confirm: string;
    danger?: boolean;
    /** Stands in for the password of an account without one */
    confirmation: string;
    /** Sends the proof. The window stays open with the text of what it throws. */
    action: (proof: TwoFactorProof) => Promise<void>;
    onclose: () => void;
  }

  let { title, text, confirm, danger = false, confirmation, action, onclose }: Props = $props();

  const form = createForm({
    password: (value) => (confirmation || value ? "" : "account.passwordRequired"),
    code: required("twoFactor.codeRequired")
  });
  let problem = $state("");

  async function send(event: SubmitEvent): Promise<boolean> {
    if (!(await form.submit(event))) {
      return false;
    }
    problem = "";
    try {
      const proof = confirmation ? { confirmation } : { password: form.values.password };
      await action({ ...proof, code: form.values.code.replace(/\s/g, "") });
      return true;
    } catch (error) {
      problem = errorText(error);
      if (error instanceof ApiError && error.code === "invalid_2fa_code") {
        form.clear("code");
      }
      return false;
    }
  }
</script>

<Dialog bind:open={() => true, onclose} {title} {confirm} {danger} onconfirm={send}>
  <p>{text}</p>
  <div class="fields">
    {#if !confirmation}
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
    <Field
      label={t("twoFactor.appOrRecovery")}
      name="two-factor-code"
      autocomplete="one-time-code"
      spellcheck={false}
      maxlength={32}
      bind:value={form.values.code}
      error={form.error("code")}
    />
  </div>
  {#if problem}
    <p class="problem" role="alert">{problem}</p>
  {/if}
</Dialog>

<style>
  p {
    margin: 0;
  }
  .fields {
    display: grid;
    gap: 14px;
    margin-top: 14px;
  }
  .problem {
    margin-top: 14px;
    font-weight: 600;
    color: var(--error);
  }
</style>
