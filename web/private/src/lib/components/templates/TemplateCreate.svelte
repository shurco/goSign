<!-- The form of a new template, with a PDF file or without pages -->
<script lang="ts">
  import { keepImport, type ImportSummary } from "@/editor/import-note.svelte";
  import { t } from "@/i18n/index.svelte";
  import type { Template } from "@/models";
  import { apiPost, apiPut } from "@/services/api";
  import { errorText } from "@/services/api-errors";
  import Band from "@/ui/Band.svelte";
  import Button from "@/ui/Button.svelte";
  import Choice from "@/ui/Choice.svelte";
  import FileDrop from "@/ui/FileDrop.svelte";
  import { toastError } from "@/ui/toast.svelte";
  import { alertUploadWarnings, pdfForm } from "@/utils/file";
  import NameInput from "./NameInput.svelte";
  import { categoryOptions } from "./view";

  interface Props {
    name: string;
    file: File | null;
    /** The folder the new template goes to, empty for the root */
    folder: string;
    onfile: (file: File) => void;
    onclose: () => void;
    oncreated: (id: string) => void;
  }

  let { name = $bindable(), file = $bindable(), folder, onfile, onclose, oncreated }: Props = $props();

  type Created = Template & { warnings?: string[]; import?: ImportSummary };

  let category = $state("");
  let busy = $state(false);
  // The reason belongs to the file that was refused: another file has none
  let error = $derived.by(() => {
    void file;
    return "";
  });

  async function create(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    const fields = { name: name.trim(), category };
    if (busy || !fields.name) {
      return;
    }
    busy = true;
    error = "";
    try {
      const { data } = file
        ? await apiPost<Created>("/templates/from-file", pdfForm(file, fields))
        : await apiPost<Created>("/templates", { name: fields.name, category: category || null });
      alertUploadWarnings(data.warnings);
      if (file) {
        keepImport(data.id, file, data.import);
      }
      if (folder) {
        // The template exists: if it cannot be moved, it stays in the root
        await apiPut(`/templates/${data.id}/move`, { folder_id: folder }).catch(toastError);
      }
      oncreated(data.id);
    } catch (e) {
      console.error("Failed to create template:", e);
      error = errorText(e);
    } finally {
      busy = false;
    }
  }
</script>

<h1 class="unseen">{t("templates.title")}</h1>
<Band tone="yellow">
  <form onsubmit={create}>
    <div class="line">
      <NameInput
        bind:value={name}
        label={t("templates.templateName")}
        placeholder={t("templates.templateName")}
        {@attach (node: HTMLElement) => node.focus()}
      />
      <button type="button" class="close" aria-label={t("common.close")} disabled={busy} onclick={onclose}>×</button>
    </div>

    <div class="body">
      <div class="file">
        <FileDrop accept=".pdf" label={file?.name ?? t("library.chooseFile")} disabled={busy} {onfile} />
        {#if file}
          <Button kind="link" disabled={busy} onclick={() => (file = null)}>{t("templates.removeFile")}</Button>
        {/if}
      </div>
      <div>
        <p class="caption">{t("templates.category")}</p>
        <Choice
          label={t("templates.category")}
          options={[{ value: "", label: t("library.noCategory") }, ...categoryOptions()]}
          disabled={busy}
          bind:value={category}
        />
      </div>
    </div>

    <p class="error" role="alert">{error}</p>
    <div class="submit">
      <Button type="submit" {busy} disabled={!name.trim()}>{t("templates.create")}</Button>
      <span aria-live="polite">
        {#if busy}
          {t("templates.uploading")}
        {:else if !name.trim()}
          {t("library.nameNeeded")}
        {:else}
          {t(file ? "library.opensEditor" : "library.emptyTemplate")}
        {/if}
      </span>
    </div>
  </form>
</Band>

<style>
  form {
    padding-block: 8px 22px;
  }
  .line {
    --name-size: clamp(44px, 7vw, 80px);
    display: flex;
    align-items: center;
    gap: 10px;
  }
  .close {
    flex: none;
    width: 44px;
    height: 44px;
    padding: 0;
    border: 0;
    font-size: 30px;
    color: inherit;
    background: none;
    cursor: pointer;
  }
  .body {
    display: flex;
    flex-wrap: wrap;
    gap: 16px 20px;
    margin-top: 14px;
  }
  .file {
    flex: 1;
    min-width: min(280px, 100%);
    text-align: right;
  }
  p {
    margin: 0;
  }
  .caption {
    margin-bottom: 5px;
    font-weight: 600;
  }
  .error {
    margin-top: 12px;
    font-weight: 600;
  }
  .error:empty {
    margin: 0;
  }
  .submit {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px 16px;
    margin-top: 16px;
  }
</style>
