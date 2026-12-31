<!--
  What can be done with a document now: the same buttons in a row and at the top of the list.
  A row also runs the first of them by a swipe, through `label()` and `act()`.
-->
<script lang="ts">
  import { useCurrentUser } from "@/composables/useCurrentUser.svelte";
  import { t } from "@/i18n/index.svelte";
  import { errorText } from "@/services/api-errors";
  import { ApiError } from "@/services/api";
  import Button from "@/ui/Button.svelte";
  import Dialog from "@/ui/Dialog.svelte";
  import { deferred, toastError } from "@/ui/toast.svelte";
  import { downloadDocument } from "@/utils/file";
  import { documentAction } from "@/utils/status";
  import { copyLinks, openSigning, remind, repeat, send, signerNames, type DocumentItem } from "./documents";

  interface Props {
    doc: DocumentItem;
    kind?: "main" | "small";
    signLabel?: string;
    downloadLabel?: string;
    /** False where the links have a window of their own */
    links?: boolean;
    /** The list has to be read again */
    onchange: () => void;
  }

  let { doc, kind = "small", signLabel, downloadLabel, links = true, onchange }: Props = $props();

  const currentUser = useCurrentUser();
  const action = $derived(documentAction(doc, currentUser.canCreate));

  let running = $state("");
  let reminded = $state(false);
  let asking = $state(false);
  let refusal = $state("");

  /** The word of the main action, nothing while there is none to run. */
  export function label(): string | undefined {
    return action && !(action === "remind" && reminded) ? t(`docs.${action}`) : undefined;
  }

  /** The main action. Signing only opens the document, sending only asks. */
  export function act(): void {
    if (running === action) {
      return;
    }
    switch (action) {
      case "sign":
        void run("sign", () => openSigning(doc));
        break;
      case "remind":
        remindLater();
        break;
      case "send":
        refusal = "";
        asking = true;
        break;
      case "download":
        void run("download", () => downloadDocument(doc.id, doc.title));
        break;
      case "repeat":
        void run("repeat", async () => {
          await repeat(doc);
          onchange();
        });
        break;
    }
  }

  // An email cannot be taken back, so it waits while "Undo" is on the screen
  function remindLater(): void {
    if (reminded) {
      return;
    }
    const asked = doc; // the screen may be gone when the request is sent
    deferred({
      message: t("docs.reminderSent"),
      apply: () => (reminded = true),
      revert: () => (reminded = false),
      commit: (init) => remind(asked, init).finally(onchange),
      sendOnHide: true
    });
  }

  async function run(name: string, work: () => Promise<void>): Promise<void> {
    running = name;
    try {
      await work();
    } catch (error) {
      console.error(`Failed to ${name} a document:`, error);
      toastError(error);
    } finally {
      running = "";
    }
  }

  // The window covers the bar, so it tells the reason itself
  async function confirmSend(): Promise<boolean> {
    refusal = "";
    try {
      await send(doc);
    } catch (error) {
      console.error("Failed to send a document:", error);
      const fields = error instanceof ApiError ? Object.values(error.data?.fields ?? {}) : [];
      refusal = [errorText(error), ...fields].join("\n");
      return false;
    }
    onchange();
    return true;
  }
</script>

{#if action === "sign"}
  <Button {kind} busy={running === "sign"} onclick={act}>{signLabel ?? t("docs.sign")}</Button>
{:else if action === "remind"}
  <Button {kind} disabled={reminded} onclick={act}>{reminded ? t("docs.reminded") : t("docs.remind")}</Button>
  {#if links}
    <Button {kind} busy={running === "links"} onclick={() => run("links", () => copyLinks(doc))}>
      {t("docs.links")}
    </Button>
  {/if}
{:else if action === "send"}
  <Button {kind} onclick={act}>{t("docs.send")}</Button>
  <Dialog bind:open={asking} title={t("docs.sendTitle")} confirm={t("docs.send")} onconfirm={confirmSend}>
    <p>{doc.title}<br />{signerNames(doc)}</p>
    <p class="refusal" role="alert">{refusal}</p>
  </Dialog>
{:else if action === "download"}
  <Button {kind} busy={running === "download"} onclick={act}>{downloadLabel ?? t("docs.download")}</Button>
{:else if action === "repeat"}
  <Button {kind} busy={running === "repeat"} onclick={act}>{t("docs.repeat")}</Button>
{/if}

<style>
  .refusal {
    color: var(--error);
    font-weight: 600;
    white-space: pre-line;
  }
  .refusal:empty {
    margin: 0;
  }
</style>
