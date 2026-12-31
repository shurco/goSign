<!--
  A cabinet without documents. Who can send starts here with a PDF of their own or with the sample,
  a viewer can only wait for the others.
-->
<script lang="ts">
  import { goto } from "$app/navigation";
  import { t } from "@/i18n/index.svelte";
  import { apiPost } from "@/services/api";
  import type { Template } from "@/models";
  import Band from "@/ui/Band.svelte";
  import Button from "@/ui/Button.svelte";
  import FileDrop from "@/ui/FileDrop.svelte";
  import InkLine from "@/ui/InkLine.svelte";
  import { toast, toastError } from "@/ui/toast.svelte";
  import { alertUploadWarnings, pdfForm } from "@/utils/file";

  interface Props {
    canCreate: boolean;
    organization: string;
  }

  let { canCreate, organization }: Props = $props();

  const STEPS = ["upload", "mark", "send"];
  const NAME_LIMIT = 255;

  // What a template is being made of, "" when none is
  let busy = $state<"" | "own" | "sample">("");

  /** A new template of the file, then its editor. The sample is made the same way: it is an ordinary template. */
  async function create(from: "own" | "sample", name: string, file: () => File | Promise<File>): Promise<void> {
    if (busy) {
      return;
    }
    busy = from;
    try {
      const { data } = await apiPost<Template & { warnings?: string[] }>(
        "/templates/from-file",
        pdfForm(await file(), { name: name.slice(0, NAME_LIMIT) })
      );
      alertUploadWarnings(data.warnings);
      await goto(`/templates/${data.id}/edit`);
    } catch (error) {
      console.error("Failed to create a template:", error);
      toastError(error);
    } finally {
      busy = "";
    }
  }

  function upload(file: File): void {
    if (file.type !== "application/pdf" && !/\.pdf$/i.test(file.name)) {
      toast(t("templates.invalidFileType"), { keep: true });
      return;
    }
    void create("own", file.name.replace(/\.pdf$/i, "") || file.name, () => file);
  }

  async function sample(): Promise<File> {
    const response = await fetch("/sample.pdf");
    if (!response.ok) {
      throw new TypeError("The sample did not load");
    }
    return new File([await response.blob()], "sample.pdf", { type: "application/pdf" });
  }
</script>

{#if canCreate}
  <Band tone="yellow" class="start">
    <h1>{t("docs.start.title")}</h1>
    <FileDrop
      accept=".pdf,application/pdf"
      label={busy === "own" ? t("docs.start.uploading") : t("docs.start.choose")}
      disabled={busy !== ""}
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
    <Band tone="lilac" class="sample">
      <img src="/sample.png" alt="" width="150" height="212" />
      <div>
        <h2>{t("docs.start.noFile")}</h2>
        <p>{t("docs.start.sampleText")}</p>
        <Button
          kind="small"
          busy={busy === "sample"}
          onclick={() => create("sample", t("docs.start.sampleName"), sample)}
        >
          {t("docs.start.trySample")}
        </Button>
      </div>
    </Band>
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
  :global(.ui .sample) {
    display: flex;
    gap: 18px;
    padding-block: 22px;
  }
  img {
    flex: none;
    align-self: flex-start;
    width: 150px;
    height: auto;
    border-radius: 8px;
    background: var(--paper);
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
    img {
      width: 104px;
    }
    h2 {
      font-size: 32px;
    }
    ol {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
