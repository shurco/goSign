<!-- Tells anybody who signed a PDF and whether it has changed since. The server keeps nothing of the file. -->
<script lang="ts">
  import { page } from "$app/state";
  import OwnDocument from "@/components/verify/OwnDocument.svelte";
  import { addedLater, inkSteps, tone, verdict, type FileReport } from "@/components/verify/report";
  import ReportDetails from "@/components/verify/ReportDetails.svelte";
  import { useShell } from "@/composables/useShell.svelte";
  import { t } from "@/i18n/index.svelte";
  import { ApiError, apiPost, refusalText } from "@/services/api";
  import Band from "@/ui/Band.svelte";
  import Button from "@/ui/Button.svelte";
  import FileDrop from "@/ui/FileDrop.svelte";
  import InkLine from "@/ui/InkLine.svelte";

  const documentID = $derived(page.url.searchParams.get("document"));

  let file = $state.raw<File | null>(null);
  let report = $state.raw<FileReport | null>(null);
  let failure = $state("");
  let checking = $state(false);

  const result = $derived(report && verdict(report));
  const color = $derived(report ? tone(report) : "plain");
  // What to do next, for the outcomes where there is something to do
  const advice = $derived.by(() => {
    if (report?.status === "unconfirmed" && report.revocation_check_off) {
      return t("verify.advice.revocationOff");
    }
    if (report?.status === "untrusted" && report.no_trust_list) {
      return t("verify.advice.noTrustList");
    }
    return report && ["revoked", "unconfirmed", "unverified"].includes(report.status)
      ? t(`verify.advice.${report.status}`)
      : "";
  });
  // The check knows the bytes. That all programs draw the same from them is only sure for our own files.
  const mayDiffer = $derived(
    report !== null && !report.document && !["unsigned", "modified", "unverified"].includes(report.status)
  );
  useShell(() => ({ tone: color }));

  function refusal(error: unknown): string {
    if (error instanceof ApiError && error.status === 422) {
      return t("verify.damaged");
    }
    if (error instanceof ApiError && error.status === 413) {
      return t("verify.tooLarge");
    }
    return refusalText(error, t("verify.failed"));
  }

  async function check(chosen: File): Promise<void> {
    const form = new FormData();
    form.append("document", chosen);

    file = chosen;
    checking = true;
    report = null;
    failure = "";
    try {
      report = (await apiPost<FileReport>("/verify/pdf", form)).data;
    } catch (error) {
      failure = refusal(error);
    } finally {
      checking = false;
    }
  }
</script>

<svelte:head>
  <title>{t("shell.verify")} · Firmisto</title>
</svelte:head>

<div class="ui verify">
  <Band tone={color}>
    <div class="verdict" role="status">
      <h1>{result ? t(`verify.status.${result}`) : t(checking ? "verify.checking" : "verify.title")}</h1>
      {#if file && (report || checking)}
        <p class="name">{file.name}</p>
      {/if}
      {#if report}
        <p>{t(`verify.status.${result}Hint`)}</p>
        {#if addedLater(report)}
          <p class="strong">{t("verify.addedLater")}</p>
        {/if}
      {/if}
    </div>
    {#if report}
      <div class="line"><InkLine steps={inkSteps(report)} size="hero" names={false} label="" /></div>
    {/if}
  </Band>

  <div class={["body", { found: report }]}>
    <div class="found-in">
      {#if documentID}
        <OwnDocument id={documentID} />
      {/if}
      {#if failure}
        <p class="failure" role="alert">{failure}</p>
      {/if}
      {#if report}
        <ReportDetails {report} />
        {#if mayDiffer}
          <p class="note">{t("verify.otherPrograms")}</p>
        {/if}
      {/if}
    </div>

    <div class="actions">
      {#if advice}
        <p class="strong">{advice}</p>
      {/if}
      {#if report?.status === "unconfirmed" && !report.revocation_check_off && file}
        <Button onclick={() => check(file!)}>{t("verify.again")}</Button>
      {/if}
      <FileDrop
        accept="application/pdf,.pdf"
        label={t(report ? "verify.another" : "verify.choose")}
        onfile={check}
        disabled={checking}
      />
      <p class="note">{t("verify.notStored")}</p>
    </div>
  </div>
</div>

<style>
  .verify {
    min-height: 100%;
  }
  .verdict {
    padding: 18px 0;
  }
  h1 {
    font-size: clamp(48px, 9vw, 108px);
  }
  .verdict p {
    margin: 8px 0 0;
  }
  .name,
  .strong {
    font-weight: 600;
  }
  .name {
    overflow-wrap: anywhere;
  }
  .line {
    margin-inline: calc(-1 * var(--gutter));
    padding-bottom: 14px;
  }

  .body {
    display: grid;
    gap: 16px 40px;
    max-width: 640px;
    padding: 22px var(--gutter);
  }
  .found-in,
  .actions {
    min-width: 0;
  }
  .found-in:empty {
    display: none;
  }
  .actions {
    display: flex;
    flex-direction: column;
    align-items: stretch;
    gap: 12px;
  }
  .actions p {
    margin: 0;
  }
  .note {
    color: var(--text-2);
  }
  .failure {
    margin: 0 0 16px;
    font-weight: 600;
    color: var(--error);
  }

  @media (min-width: 960px) {
    .body.found {
      grid-template-columns: minmax(0, 1fr) 360px;
      max-width: none;
    }
  }
</style>
