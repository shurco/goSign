<!--
  Sending one template to the people of a CSV file: file, columns, check, send. The address names the
  bulk send (?batch=), so the page can be left and come back to; ?template= chooses the template.
-->
<script lang="ts">
  import { tick, untrack } from "svelte";
  import { goto } from "$app/navigation";
  import { page } from "$app/state";
  import { loadBatch, stepOf, type Batch, type View } from "@/components/batches/batches";
  import BatchList from "@/components/batches/BatchList.svelte";
  import CheckStep from "@/components/batches/CheckStep.svelte";
  import FileStep from "@/components/batches/FileStep.svelte";
  import MappingStep from "@/components/batches/MappingStep.svelte";
  import Progress from "@/components/batches/Progress.svelte";
  import ReviewStep from "@/components/batches/ReviewStep.svelte";
  import NoAccess from "@/components/shell/NoAccess.svelte";
  import { useCurrentUser } from "@/composables/useCurrentUser.svelte";
  import { useShell } from "@/composables/useShell.svelte";
  import { t } from "@/i18n/index.svelte";
  import { ApiError, loadErrorText } from "@/services/api";
  import Band from "@/ui/Band.svelte";
  import Button from "@/ui/Button.svelte";
  import InkLine from "@/ui/InkLine.svelte";
  import { can } from "@/utils/can";

  const STEPS = ["file", "columns", "check", "send"] as const;

  const currentUser = useCurrentUser();
  /** Without it there is no bulk send at all: the server refuses the reads too */
  const allowed = $derived(can("batch.write"));
  const asked = $derived(page.url.searchParams.get("batch") ?? "");

  let batch = $state.raw<Batch | null>(null);
  let view = $state<View>(null);
  let missing = $state(false);
  let failure = $state("");
  let body: HTMLElement | undefined = $state();

  const step = $derived(stepOf(batch, view));
  const names = $derived(STEPS.map((name) => t(`batches.steps.${name}`)));
  const line = $derived(
    names.map((label, i) => ({
      label,
      state:
        i < step || batch?.state === "done" ? ("done" as const) : i === step ? ("open" as const) : ("waiting" as const)
    }))
  );
  const tone = $derived(batch?.state === "done" ? "mint" : batch?.state === "cancelled" ? "yellow" : "lilac");

  // Only the answer to the last question is shown
  let turn = 0;

  async function load(id: string): Promise<void> {
    const own = ++turn;
    missing = false;
    failure = "";
    if (id && batch?.id === id) {
      return; // it has just been uploaded
    }
    batch = null;
    view = null;
    if (!id) {
      return;
    }
    try {
      const next = await loadBatch(id);
      if (own === turn) {
        batch = next;
      }
    } catch (error) {
      if (own === turn) {
        console.error("Failed to load a bulk send:", error);
        missing = error instanceof ApiError && error.status === 404;
        failure = missing ? "" : loadErrorText(error);
      }
    }
  }

  $effect(() => {
    const id = asked;
    if (allowed) {
      untrack(() => void load(id));
    }
  });

  /** Goes to another step by a button: the button is gone, so the new step takes the focus. */
  async function show(next: Batch | null, nextView: View = null): Promise<void> {
    batch = next;
    view = nextView;
    await tick();
    body?.focus();
  }

  async function uploaded(next: Batch): Promise<void> {
    await show(next);
    await goto(`/documents/import?batch=${next.id}`);
    // The navigation takes the focus away from the new step
    body?.focus();
  }

  async function chooseFile(): Promise<void> {
    const template = batch?.template_id;
    await goto(`/documents/import${template ? `?template=${template}` : ""}`);
    await show(null);
  }

  useShell(() => ({
    tone,
    back: { href: "/documents", label: t("docs.allDocuments") }
  }));
</script>

<svelte:head>
  <title>{t("batches.title")} · Firmisto</title>
</svelte:head>

<div class="ui import">
  {#if !currentUser.profile}
    <div class="body">
      {#if currentUser.loadFailed}
        <p role="alert">{t("errors.loadFailed")}</p>
        <Button kind="small" onclick={currentUser.loadUserData}>{t("docs.retry")}</Button>
      {:else}
        <p role="status">{t("common.loading")}</p>
      {/if}
    </div>
  {:else if !allowed}
    <NoAccess title={t("send.noAccess")}>
      <Button href="/documents">{t("shell.error.toDocuments")}</Button>
    </NoAccess>
  {:else}
    <Band {tone} class="head">
      <a class="back" href="/documents"><span class="arrow" aria-hidden="true">←</span>{t("docs.allDocuments")}</a>
      <h1><span class="wide">{t("batches.title")}</span><span class="narrow">{names[step]}</span></h1>
      <InkLine
        steps={line}
        size="band"
        current={step}
        label={t("batches.stepsLabel", { n: step + 1, name: names[step] })}
      />
    </Band>

    <div class="body" bind:this={body} tabindex="-1">
      {#if missing}
        <h2>{t("shell.error.notFound")}</h2>
        <p>{t("batches.notFound")}</p>
        <Button kind="small" href="/documents/import">{t("batches.title")}</Button>
      {:else if failure}
        <p role="alert">{failure}</p>
        <Button kind="small" onclick={() => load(asked)}>{t("docs.retry")}</Button>
      {:else if asked && !batch}
        <p role="status">{t("common.loading")}</p>
      {:else if batch && step === 0}
        <!-- Never sent, and its data is erased -->
        <p>{t("batches.erased.unstarted")}</p>
        <Button kind="small" href="/documents/import">{t("batches.erased.upload")}</Button>
      {:else if !batch}
        <FileStep preselect={page.url.searchParams.get("template") ?? ""} onuploaded={uploaded} />
        <BatchList />
      {:else if step === 1}
        {#key batch.id}
          <MappingStep {batch} onchecked={(next) => show(next)} onback={chooseFile} />
        {/key}
      {:else if step === 2}
        <CheckStep {batch} onnext={() => show(batch, "send")} onback={() => show(batch, "columns")} />
      {:else if batch.state === "checked"}
        <ReviewStep {batch} onstarted={(next) => show(next)} onback={() => show(batch)} />
      {:else}
        <Progress {batch} onchange={(next) => (batch = next)} />
      {/if}
    </div>
  {/if}
</div>

<style>
  .import {
    min-height: 100%;
  }
  .import :global(.head) {
    padding-bottom: 14px;
  }
  h1 {
    margin: 0 0 8px;
    font-size: clamp(46px, 9vw, 80px);
  }
  .back {
    display: inline-block;
    font: 600 21px/44px var(--font-display);
    text-decoration: none;
  }
  .narrow {
    display: none;
  }
  .body {
    box-sizing: border-box;
    max-width: 760px;
    margin-inline: auto;
    padding: 22px var(--gutter);
  }
  /* It takes the focus only after a step */
  .body:focus {
    outline: none;
    box-shadow: none;
  }

  /* On a phone the top bar has the way back, and the heading is the step */
  @media (max-width: 767.98px) {
    .back,
    .wide {
      display: none;
    }
    .narrow {
      display: inline;
    }
    h1 {
      padding-top: 6px;
    }
  }
</style>
