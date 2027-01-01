<!--
  "Try the sample": a ready PDF for a cabinet that has no file of its own yet. An empty screen with
  an upload of its own passes its starter, so that only one template is made at a time.
-->
<script module lang="ts">
  import { goto } from "$app/navigation";
  import { keepImport, type ImportSummary } from "@/editor/import-note.svelte";
  import { t } from "@/i18n/index.svelte";
  import { apiPost } from "@/services/api";
  import type { Template } from "@/models";
  import { toastError } from "@/ui/toast.svelte";
  import { alertUploadWarnings, pdfForm } from "@/utils/file";

  const NAME_LIMIT = 255;

  /** Makes a template of a PDF and opens its editor. The sample is an ordinary template too. */
  export function createStarter() {
    // What a template is being made of, "" when none is
    let busy = $state<"" | "own" | "sample">("");

    return {
      get busy() {
        return busy;
      },
      async create(from: "own" | "sample", name: string, file: () => File | Promise<File>): Promise<void> {
        if (busy) {
          return;
        }
        busy = from;
        try {
          const sent = await file();
          const { data } = await apiPost<Template & { warnings?: string[]; import?: ImportSummary }>(
            "/templates/from-file",
            pdfForm(sent, { name: name.slice(0, NAME_LIMIT) })
          );
          alertUploadWarnings(data.warnings);
          keepImport(data.id, sent, data.import);
          await goto(`/templates/${data.id}/edit`);
        } catch (error) {
          console.error("Failed to create a template:", error);
          toastError(error);
        } finally {
          busy = "";
        }
      }
    };
  }

  async function sample(): Promise<File> {
    const response = await fetch("/sample.pdf");
    if (!response.ok) {
      throw new TypeError("The sample did not load");
    }
    return new File([await response.blob()], "sample.pdf", { type: "application/pdf" });
  }
</script>

<script lang="ts">
  import Band from "@/ui/Band.svelte";
  import Button from "@/ui/Button.svelte";

  let { starter = createStarter() }: { starter?: ReturnType<typeof createStarter> } = $props();
</script>

<Band tone="lilac" class="sample">
  <img src="/sample.png" alt="" width="150" height="212" />
  <div>
    <h2>{t("docs.start.noFile")}</h2>
    <p>{t("docs.start.sampleText")}</p>
    <Button
      kind="small"
      busy={starter.busy === "sample"}
      onclick={() => starter.create("sample", t("docs.start.sampleName"), sample)}
    >
      {t("docs.start.trySample")}
    </Button>
  </div>
</Band>

<style>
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
  h2 {
    font-size: 36px;
  }
  p {
    margin: 8px 0 12px;
  }

  @media (max-width: 767.98px) {
    img {
      width: 104px;
    }
    h2 {
      font-size: 32px;
    }
  }
</style>
