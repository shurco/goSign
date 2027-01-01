<!-- Where the way ends: signed, declined or closed. -->
<script lang="ts">
  import type { Snippet } from "svelte";
  import { t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";
  import InkLine from "@/ui/InkLine.svelte";
  import EndLine from "./EndLine.svelte";
  import type { Ending } from "./endings";
  import { signerLine } from "./line";
  import PdfButton from "./PdfButton.svelte";
  import Screen from "./Screen.svelte";
  import type { PortalState } from "./state.svelte";
  import { toInkPath } from "./stroke";
  import { endingText, momentText } from "./wording";

  let { portal, ending, sender, menu }: { portal: PortalState; ending: Ending; sender: string; menu: Snippet } =
    $props();

  // In a frame the link opens a tab of its own: the rest of the app does not belong inside another site
  const framed = window.parent !== window;
  const data = $derived(portal.data);
  const receipt = $derived(portal.submission.receipt);
  const signed = $derived(ending === "signed" || ending === "completed");
  const tone = $derived(
    signed ? "mint" : ["expired", "voided", "not_found"].includes(ending) ? "ink" : ("lilac" as const)
  );
  const text = $derived(endingText(portal, ending));
  const time = $derived(momentText(data?.me.signed_at));
  const allSigned = $derived(data?.state === "completed" || receipt?.completed === true);
  const path = $derived.by(() => {
    const drawn = portal.drawnSignature();
    return drawn && toInkPath(drawn, { width: 100, height: 60 });
  });
</script>

<Screen {tone} {sender} {menu}>
  <h1>{text.title}</h1>
  {#if signed && data?.signers?.length}
    <InkLine steps={signerLine(data.signers, t("portal.you"), path)} size="band" />
  {:else if !signed}
    <EndLine {ending} />
  {/if}
  <p>{text.body}</p>
  {#if signed && receipt}
    {#each receipt.signature_ids as number (number)}
      <p class="row"><span>{t("portal.end.signatureId")}</span><strong>{number}</strong></p>
    {/each}
  {:else if !signed && data}
    <p class="row"><span>{t("portal.end.document")}</span><strong>{data.title}</strong></p>
    <p class="row"><span>{t("portal.end.sender")}</span><strong>{sender}</strong></p>
  {/if}
  {#if signed && time && !receipt}
    <p>{t("portal.end.signedAt", { time })}</p>
  {/if}
  {#snippet footer()}
    {#if signed && allSigned}
      <Button kind="link" href="/verify" target={framed ? "_blank" : undefined}>{t("portal.end.verify")}</Button>
      <PdfButton {portal} />
    {:else if ending === "not_your_turn"}
      <Button onclick={() => portal.load()}>{t("portal.end.reload")}</Button>
    {/if}
  {/snippet}
</Screen>

<style>
  .row {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    gap: 4px 12px;
    padding-bottom: 8px;
    border-bottom: 2px solid var(--line);
  }
  strong {
    font: 800 22px/1.1 var(--font-display);
  }
</style>
