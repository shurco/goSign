<!--
  A cabinet without documents. Who can send starts here with a PDF of their own or with the sample,
  a viewer can only wait for the others.
-->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import Band from "@/ui/Band.svelte";
  import FileDrop from "@/ui/FileDrop.svelte";
  import InkLine from "@/ui/InkLine.svelte";
  import { toast } from "@/ui/toast.svelte";
  import { pdfRefusal } from "@/utils/file";
  import SampleBand, { createStarter } from "./SampleBand.svelte";

  interface Props {
    canCreate: boolean;
    organization: string;
  }

  let { canCreate, organization }: Props = $props();

  const STEPS = ["upload", "mark", "send"];
  const starter = createStarter();

  function upload(file: File): void {
    const refusal = pdfRefusal(file);
    if (refusal) {
      toast(refusal, { keep: true });
      return;
    }
    void starter.create("own", file.name.replace(/\.pdf$/i, "") || file.name, () => file);
  }
</script>

{#if canCreate}
  <Band tone="yellow" class="start">
    <h1>{t("docs.start.title")}</h1>
    <FileDrop
      accept=".pdf,application/pdf"
      label={starter.busy === "own" ? t("docs.start.uploading") : t("docs.start.choose")}
      disabled={starter.busy !== ""}
      onfile={upload}
    />
    <p>{t("docs.start.limit")}</p>
  </Band>

  <div class="below">
    <section>
      <h2>{t("docs.start.next")}</h2>
      <ol>
        {#each STEPS as step (step)}
          <li>
            <b>{t(`docs.start.steps.${step}.title`)}</b>
            <span>{t(`docs.start.steps.${step}.text`)}</span>
          </li>
        {/each}
      </ol>
    </section>
    <SampleBand {starter} />
  </div>
{:else}
  <Band tone="lilac" class="start">
    <h1>{t("docs.start.nothingYet")}</h1>
    <div class="line">
      <InkLine steps={[{ label: "", state: "waiting" }]} size="band" names={false} label="" />
    </div>
  </Band>
  <p class="viewer">{t("docs.start.viewer", { organization })}</p>
{/if}

<style>
  :global(.ui .start) {
    padding-block: 6px 26px;
  }
  h1 {
    margin-bottom: 18px;
    font-size: clamp(84px, 12vw, 148px);
  }
  p {
    margin: 8px 0 12px;
  }
  .below {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 430px);
  }
  section {
    padding: 30px var(--gutter);
  }
  h2 {
    font-size: 36px;
  }
  ol {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 16px;
    margin: 16px 0 0;
    padding: 0;
    list-style: none;
    counter-reset: step;
  }
  li {
    counter-increment: step;
    overflow-wrap: anywhere;
  }
  li::before {
    content: counter(step);
    display: block;
    width: 34px;
    height: 34px;
    margin-bottom: 8px;
    border-radius: 50%;
    font: 800 24px/34px var(--font-display);
    text-align: center;
    color: var(--paper);
    background: var(--ink);
  }
  li b {
    display: block;
    margin-bottom: 5px;
    font: 800 29px/0.95 var(--font-display);
  }
  .line {
    margin-inline: calc(-1 * var(--gutter));
  }
  .viewer {
    margin: 0;
    padding: 20px var(--gutter);
    font-size: 16px;
  }

  @media (max-width: 767.98px) {
    .below {
      display: flex;
      flex-direction: column;
    }
    /* On a phone the sample comes before the steps */
    :global(.ui .sample) {
      order: -1;
    }
    h2 {
      font-size: 32px;
    }
    ol {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
