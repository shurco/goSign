<!-- What can be done with a document on its page: one main action and the others beside it. -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import { apiPost } from "@/services/api";
  import { errorText } from "@/services/api-errors";
  import Button from "@/ui/Button.svelte";
  import Dialog from "@/ui/Dialog.svelte";
  import Field from "@/ui/Field.svelte";
  import { toast } from "@/ui/toast.svelte";
  import { linkSigners, sideActions, type DocumentDetail, type JournalEvent } from "./detail";
  import DocumentActions from "./DocumentActions.svelte";
  import type { DocumentItem } from "./documents";
  import LinksDialog from "./LinksDialog.svelte";
  import SealState from "./SealState.svelte";

  interface Props {
    doc: DocumentDetail;
    item: DocumentItem;
    journal: JournalEvent[];
    canWrite: boolean;
    /** The server would refuse a reminder now */
    tooSoon: boolean;
    onchange: () => Promise<void>;
  }

  let { doc, item, journal, canWrite, tooSoon, onchange }: Props = $props();

  const side = $derived(sideActions(doc, canWrite));

  let showLinks = $state(false);
  let voiding = $state(false);
  let reason = $state("");
  let missing = $state("");
  let refusal = $state("");

  function askVoid(): void {
    reason = "";
    missing = "";
    refusal = "";
    voiding = true;
  }

  async function confirmVoid(): Promise<boolean> {
    refusal = "";
    missing = reason.trim() ? "" : t("history.reasonRequired");
    if (missing) {
      return false;
    }
    try {
      await apiPost(`/documents/${doc.id}/void`, { reason });
    } catch (error) {
      console.error("Failed to revoke a document:", error);
      refusal = errorText(error);
      return false;
    }
    toast(t("history.voided"));
    void onchange();
    return true;
  }
</script>

<div class="actions">
  {#if doc.status === "completed" && !doc.sealed}
    <SealState documentId={doc.id} {journal} {canWrite} {onchange} />
  {:else}
    <DocumentActions
      doc={item}
      {onchange}
      kind="main"
      links={false}
      {tooSoon}
      signLabel={t("docs.sign")}
      downloadLabel={t("history.download")}
    />
  {/if}
  {#if side.links}
    <Button kind="small" onclick={() => (showLinks = true)}>{t("history.links")}</Button>
  {/if}
  {#if side.verify}
    <Button kind="small" href="/verify?document={encodeURIComponent(doc.id)}">{t("history.verify")}</Button>
  {/if}
  {#if side.void}
    <Button kind="small" onclick={askVoid}>{t("history.void")}</Button>
  {/if}
</div>

<LinksDialog bind:open={showLinks} documentId={doc.id} signers={linkSigners(doc)} roles={doc.form?.roles} />

<Dialog bind:open={voiding} title={t("history.voidTitle")} confirm={t("history.void")} danger onconfirm={confirmVoid}>
  <p>{t("history.voidWarning")}</p>
  <Field label={t("history.reason")} type="textarea" bind:value={reason} maxlength={1000} error={missing} />
  <p class="refusal" role="alert">{refusal}</p>
</Dialog>

<style>
  .actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px 8px;
  }
  .refusal {
    color: var(--error);
    font-weight: 600;
  }
  .refusal:empty {
    margin: 0;
  }
</style>
