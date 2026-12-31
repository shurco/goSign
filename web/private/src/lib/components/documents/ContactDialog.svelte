<!-- Another address, or another person, for a signer who has not signed. -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import { apiPatch } from "@/services/api";
  import { errorText } from "@/services/api-errors";
  import Dialog from "@/ui/Dialog.svelte";
  import Field from "@/ui/Field.svelte";
  import { toast } from "@/ui/toast.svelte";
  import type { SignerDetail } from "./detail";

  interface Props {
    open: boolean;
    documentId: string;
    signer: SignerDetail;
    onchange: () => void;
  }

  let { open = $bindable(), documentId, signer, onchange }: Props = $props();

  let name = $state("");
  let email = $state("");
  let phone = $state("");
  let refusal = $state("");

  // Filled when the window opens, and left alone while the page is read again
  let wasOpen = false;
  $effect.pre(() => {
    if (open && !wasOpen) {
      ({ name, email } = signer);
      // The old number must not go to a new person, so it is never filled in
      phone = "";
      refusal = "";
    }
    wasOpen = open;
  });

  async function save(): Promise<boolean> {
    if (!name.trim() || !email.trim()) {
      refusal = t("history.contactRequired");
      return false;
    }
    try {
      await apiPatch(`/documents/${documentId}/signers/${signer.id}`, { name, email, phone });
    } catch (error) {
      console.error("Failed to change a signer:", error);
      refusal = errorText(error);
      return false;
    }
    toast(t(signer.delivery === "link" ? "history.contactSavedLink" : "history.contactSaved"));
    onchange();
    return true;
  }
</script>

<Dialog bind:open title={t("history.fixAddress")} confirm={t("history.save")} onconfirm={save}>
  <p>{t("history.fixWarning")}</p>
  <Field label={t("history.name")} bind:value={name} autocomplete="off" maxlength={255} />
  <Field label={t("history.email")} type="email" bind:value={email} autocomplete="off" maxlength={254} />
  <Field
    label={t("history.newPhone")}
    type="tel"
    bind:value={phone}
    autocomplete="off"
    maxlength={64}
    hint={t("history.phoneHint")}
  />
  <p class="refusal" role="alert">{refusal}</p>
</Dialog>

<style>
  .refusal {
    color: var(--error);
    font-weight: 600;
  }
  .refusal:empty {
    margin: 0;
  }
</style>
