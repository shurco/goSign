<!-- A signer of a document: who, what has happened, and what has been attached. -->
<script lang="ts">
  import { t, te } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";
  import { downloadAttachment } from "@/utils/file";
  import ContactDialog from "./ContactDialog.svelte";
  import type { DocumentDetail, SignerDetail } from "./detail";

  interface Props {
    doc: DocumentDetail;
    signer: SignerDetail;
    number: number;
    me: boolean;
    canWrite: boolean;
    time: (value: string) => string;
    onchange: () => void;
  }

  let { doc, signer, number, me, canWrite, time, onchange }: Props = $props();

  let fixing = $state(false);

  const inTurn = $derived(signer.state === "invited" || signer.state === "opened");
  // The server takes a change while the document is out and the signer has neither signed nor declined
  const fixable = $derived(canWrite && doc.status === "sent" && (inTurn || signer.state === "waiting"));

  // A document that is over waits for nobody
  const words = $derived.by(() => {
    if (signer.state === "signed" || signer.state === "declined" || doc.status === "sent") {
      return t(`history.state.${signer.state}`);
    }
    return t(doc.status === "draft" ? "history.state.notSent" : "history.state.unsigned");
  });

  const moments = $derived(
    (
      [
        ["history.invitedAt", signer.invited_at],
        ["history.openedAt", signer.opened_at],
        ["history.signedAt", signer.signed_at],
        ["history.declinedAt", signer.declined_at]
      ] as const
    ).filter(([, at]) => at)
  );

  const method = $derived(`history.method.${signer.method}`);
  const trace = $derived(
    [te(method) && t(method), signer.ip && `IP ${signer.ip}`, signer.location].filter(Boolean).join(", ")
  );

  const size = (bytes: number): string =>
    bytes < 1024 * 1024 ? `${Math.max(1, Math.round(bytes / 1024))} KB` : `${(bytes / 1024 / 1024).toFixed(1)} MB`;
</script>

<li>
  <div class="who">
    <b>{number}. {signer.name.trim() || t("ui.noName")}{me ? ` (${t("docs.you")})` : ""}</b>
    <small>{[signer.email, signer.phone].filter(Boolean).join(", ")}</small>
  </div>
  <p class="state">{words}</p>
  {#each moments as [key, at] (key)}
    <small>{t(key, { time: time(at!) })}</small>
  {/each}
  {#if trace}
    <small>{trace}</small>
  {/if}
  {#if signer.decline_reason}
    <p>{t("docs.feed.reason", { reason: signer.decline_reason })}</p>
  {/if}
  {#if signer.files?.length}
    <ul aria-label={t("history.files")}>
      {#each signer.files as file (file.file_id)}
        <li>
          <Button kind="link" onclick={() => downloadAttachment(file.file_id, file.name)}>{file.name}</Button>
          <small>{size(file.size)}</small>
        </li>
      {/each}
    </ul>
  {/if}
  {#if fixable}
    <Button kind="link" onclick={() => (fixing = true)}>{t("history.fixAddress")}</Button>
  {/if}
  <!-- Outside of the condition: a signature that comes meanwhile must not take the window away -->
  <ContactDialog bind:open={fixing} documentId={doc.id} {signer} {onchange} />
</li>

<style>
  li {
    padding: 10px 0;
    border-top: 1px solid var(--line);
    overflow-wrap: anywhere;
  }
  b {
    display: block;
    font-weight: 600;
  }
  small {
    display: block;
    font-size: 13px;
    color: var(--text-2);
  }
  .state {
    margin: 4px 0 0;
    font-weight: 600;
  }
  p {
    margin: 4px 0 0;
  }
  ul {
    margin: 4px 0 0;
    padding: 0;
    list-style: none;
  }
  ul li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0 10px;
    padding: 0;
    border: 0;
  }
</style>
