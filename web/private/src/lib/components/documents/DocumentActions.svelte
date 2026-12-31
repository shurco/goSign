<!--
  What can be done with a document now: the same buttons in a row and at the top of the list.
  A row also runs the first of them by a swipe, through `label()` and `act()`.
-->
<script lang="ts">
  import { goto } from "$app/navigation";
  import { useCurrentUser } from "@/composables/useCurrentUser.svelte";
  import { t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";
  import { deferred, toastError } from "@/ui/toast.svelte";
  import { downloadDocument } from "@/utils/file";
  import { documentAction } from "@/utils/status";
  import { copyLinks, openSigning, remind, type DocumentItem } from "./documents";

  interface Props {
    doc: DocumentItem;
    kind?: "main" | "small";
    signLabel?: string;
    downloadLabel?: string;
    /** False where the links have a window of their own */
    links?: boolean;
    /** The server would refuse a reminder now */
    tooSoon?: boolean;
    /** The list has to be read again */
    onchange: () => void;
  }

  let { doc, kind = "small", signLabel, downloadLabel, links = true, tooSoon = false, onchange }: Props = $props();

  const currentUser = useCurrentUser();
  const action = $derived(documentAction(doc, currentUser.canCreate));

  let running = $state("");
  let reminded = $state(false);

  // A draft is finished, and a closed document repeated, on the send page
  const sendPage = $derived(`/documents/new?${action === "send" ? "draft" : "from"}=${encodeURIComponent(doc.id)}`);

  /** The word of the main action, nothing while there is none to run. */
  export function label(): string | undefined {
    if (action === "send") {
      return t("send.finish");
    }
    return action && !(action === "remind" && reminded) ? t(`docs.${action}`) : undefined;
  }

  /** The main action. Signing only opens the document, finishing and repeating only the send page. */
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
      case "repeat":
        void goto(sendPage);
        break;
      case "download":
        void run("download", () => downloadDocument(doc.id, doc.title));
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
</script>

{#if action === "sign"}
  <Button {kind} busy={running === "sign"} onclick={act}>{signLabel ?? t("docs.sign")}</Button>
{:else if action === "remind"}
  <Button {kind} disabled={reminded || tooSoon} onclick={act}>
    {reminded ? t("docs.reminded") : t("docs.remind")}
  </Button>
  {#if links}
    <Button {kind} busy={running === "links"} onclick={() => run("links", () => copyLinks(doc))}>
      {t("docs.links")}
    </Button>
  {/if}
{:else if action === "send"}
  <Button {kind} href={sendPage}>{t("send.finish")}</Button>
{:else if action === "download"}
  <Button {kind} busy={running === "download"} onclick={act}>{downloadLabel ?? t("docs.download")}</Button>
{:else if action === "repeat"}
  <Button {kind} href={sendPage}>{t("docs.repeat")}</Button>
{/if}
