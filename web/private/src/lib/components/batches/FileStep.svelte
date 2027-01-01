<!-- Step 1: the template and the CSV file. A file that is not UTF-8 is asked about its encoding. -->
<script lang="ts">
  import Loaded from "@/components/settings/Loaded.svelte";
  import { errorText } from "@/services/api-errors";
  import { t } from "@/i18n/index.svelte";
  import type { Template } from "@/models";
  import { ApiError } from "@/services/api";
  import { loadTemplates } from "@/services/templates";
  import Button from "@/ui/Button.svelte";
  import Choice from "@/ui/Choice.svelte";
  import Field from "@/ui/Field.svelte";
  import FileDrop from "@/ui/FileDrop.svelte";
  import Actions from "./Actions.svelte";
  import { firstDataLine, MAX_CSV_BYTES, uploadBatch, type Batch } from "./batches";

  interface Props {
    /** Template that is chosen from the start */
    preselect: string;
    onuploaded: (batch: Batch) => void;
  }

  let { preselect, onuploaded }: Props = $props();

  let templates = $state.raw<Template[]>([]);
  let templateId = $state("");
  let templateError = $state("");
  let file = $state.raw<File | null>(null);
  let failure = $state("");
  /** Empty until the server has said that the file is not UTF-8 */
  let encoding = $state<"" | "windows-1251" | "windows-1252">("");
  let busy = $state(false);

  const tooLarge = $derived(!!file && file.size > MAX_CSV_BYTES);

  async function load(): Promise<void> {
    templates = await loadTemplates();
    templateId = templates.some((template) => template.id === preselect) ? preselect : "";
  }

  function take(chosen: File): void {
    file = chosen;
    encoding = "";
    failure = "";
  }

  async function upload(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    templateError = templateId ? "" : t("batches.chooseTemplate");
    failure = file ? "" : t("batches.noFile");
    if (busy || !templateId || !file || tooLarge) {
      return;
    }
    busy = true;
    try {
      onuploaded(await uploadBatch(file, templateId, encoding));
    } catch (error) {
      console.error("Failed to upload a list:", error);
      const code = error instanceof ApiError ? error.code : "";
      if (code === "csv_encoding") {
        encoding = "windows-1251";
      } else {
        failure = code === "fields_invalid" ? t("batches.noSigners") : errorText(error);
      }
    } finally {
      busy = false;
    }
  }
</script>

<Loaded {load}>
  {#if templates.length}
    <form novalidate onsubmit={upload}>
      <Field
        label={t("batches.template")}
        type="select"
        options={[
          { value: "", label: t("batches.chooseTemplate") },
          ...templates.map((template) => ({ value: template.id, label: template.name }))
        ]}
        error={templateError}
        bind:value={templateId}
      />

      {#if file && tooLarge}
        <div class="card" data-tone="red" role="alert">
          <p><b>{t("batches.tooLarge")}</b></p>
          <p>{t("batches.split")}</p>
        </div>
      {:else if file}
        <p class="file">{t("batches.chosenFile", { name: file.name })}</p>
      {/if}
      <FileDrop
        accept=".csv,text/csv"
        label={file ? t("batches.otherFile") : t("batches.chooseFile")}
        disabled={busy}
        onfile={take}
      />
      <p class="failure" role="alert">{failure}</p>

      {#if file && encoding}
        <div class="card" data-tone="yellow">
          <h2>{t("batches.encoding.title")}</h2>
          <p>{t("batches.encoding.text")}</p>
          <Choice
            label={t("batches.encoding.label")}
            options={[
              { value: "windows-1251", label: t("batches.encoding.cyrillic") },
              { value: "windows-1252", label: t("batches.encoding.latin") }
            ]}
            bind:value={encoding}
          />
          {#await firstDataLine(file, encoding) then line}
            <p role="status"><b>{t("batches.encoding.preview", { text: line })}</b></p>
          {/await}
          <Button type="submit" {busy}>{t("batches.encoding.continue")}</Button>
        </div>
      {/if}

      <p class="limits">{t("batches.limits")}</p>
      {#if !encoding}
        <Actions>
          <Button type="submit" {busy}>{t("batches.next")}</Button>
        </Actions>
      {/if}
    </form>
  {:else}
    <p>{t("batches.noTemplates")}</p>
    <Button kind="small" href="/templates">{t("batches.toTemplates")}</Button>
  {/if}
</Loaded>

<style>
  .file {
    margin: 0 0 8px;
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  .failure {
    margin: 8px 0 0;
    font-weight: 600;
    color: var(--error);
  }
  .failure:empty {
    margin: 0;
  }
  .card {
    margin-bottom: 12px;
    padding: 16px 18px;
    border-radius: 16px;
    color: var(--text);
    background: var(--band);
  }
  .card p {
    margin: 8px 0;
    overflow-wrap: anywhere;
  }
  .card h2 {
    font-size: 30px;
  }
  .limits {
    margin: 8px 0 0;
    font-size: 14px;
    color: var(--text-2);
  }
</style>
