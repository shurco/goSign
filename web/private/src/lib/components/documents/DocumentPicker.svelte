<!-- Which document is sent: a template found by its name, or a new one made from a PDF file. -->
<script lang="ts">
  import { keepImport, type ImportSummary } from "@/editor/import-note.svelte";
  import { t } from "@/i18n/index.svelte";
  import { matchesName } from "@/components/templates/view";
  import type { Template, TemplateFolder } from "@/models";
  import { apiPost, loadErrorText } from "@/services/api";
  import { loadFolders, loadTemplates } from "@/services/templates";
  import Button from "@/ui/Button.svelte";
  import Field from "@/ui/Field.svelte";
  import FileDrop from "@/ui/FileDrop.svelte";
  import { alertUploadWarnings, pdfForm, pdfRefusal, uploadErrorText } from "@/utils/file";

  interface Props {
    /** Name of the chosen document, empty while nothing is chosen */
    name: string;
    error?: string;
    onpick: (templateId: string) => void;
    /** A template has been made from a file: it has no fields yet */
    onupload: (templateId: string) => void;
  }

  let { name, error = "", onpick, onupload }: Props = $props();

  // Open by itself while nothing is chosen
  let opened = $state(false);
  const open = $derived(!name || opened);

  let search = $state("");
  let library = $state.raw<{ templates: Template[]; folders: TemplateFolder[] } | null>(null);
  let failure = $state("");
  let uploading = $state(false);
  let asked = false;

  async function load(): Promise<void> {
    failure = "";
    try {
      const [templates, folders] = await Promise.all([loadTemplates(), loadFolders()]);
      library = { templates, folders };
    } catch (e) {
      console.error("Failed to load templates:", e);
      failure = loadErrorText(e);
      asked = false;
    }
  }

  $effect(() => {
    if (open && !asked) {
      asked = true;
      void load();
    }
  });

  // Favorites first, then the last changed
  const found = $derived(
    (library?.templates ?? [])
      .filter((template) => matchesName(template.name, search.trim()))
      .sort(
        (a, b) => Number(b.is_favorite) - Number(a.is_favorite) || Date.parse(b.updated_at) - Date.parse(a.updated_at)
      )
  );
  const folderName = (template: Template) =>
    library?.folders.find((folder) => folder.id === template.folder_id)?.name ?? "";

  function pick(id: string): void {
    opened = false;
    search = "";
    onpick(id);
  }

  async function upload(file: File): Promise<void> {
    if (uploading) {
      return;
    }
    failure = pdfRefusal(file) ?? "";
    if (failure) {
      return;
    }
    uploading = true;
    try {
      const title = [...file.name.replace(/\.pdf$/i, "")].slice(0, 255).join("");
      const { data } = await apiPost<Template & { warnings?: string[]; import?: ImportSummary }>(
        "/templates/from-file",
        pdfForm(file, { name: title })
      );
      alertUploadWarnings(data.warnings);
      keepImport(data.id, file, data.import);
      onupload(data.id);
    } catch (e) {
      console.error("Failed to upload a document:", e);
      failure = uploadErrorText(e, t("errors.generic"));
    } finally {
      uploading = false;
    }
  }
</script>

<div class="picker" data-field="document">
  <p class="label">{t("send.document")}</p>
  {#if name}
    <div class="chosen">
      <strong>{name}</strong>
      <Button kind="link" aria-expanded={open} onclick={() => (opened = !open)}>{t("send.change")}</Button>
    </div>
  {/if}
  <p class="error" aria-live="polite">{error}</p>

  {#if open}
    <Field label={t("send.findTemplate")} type="search" bind:value={search} />
    <ul>
      {#each found as template (template.id)}
        <li>
          <button type="button" onclick={() => pick(template.id)}>
            <span class="title">
              {#if template.is_favorite}<span aria-hidden="true">★</span>{/if}
              {template.name}
            </span>
            <small>{folderName(template)}</small>
          </button>
        </li>
      {:else}
        <li class="none">{library ? t("send.noTemplates") : t("common.loading")}</li>
      {/each}
    </ul>
    <FileDrop
      accept=".pdf"
      label={uploading ? t("templates.uploading") : t("send.upload")}
      disabled={uploading}
      onfile={upload}
    />
    <p class="error" role="alert">{failure}</p>
    {#if failure && !library}
      <Button kind="link" onclick={load}>{t("docs.retry")}</Button>
    {/if}
  {/if}
</div>

<style>
  .picker {
    min-width: 0;
    margin-bottom: 16px;
  }
  .label {
    margin: 0 0 4px;
    padding: 6px 0;
    font-weight: 600;
  }
  .chosen {
    display: flex;
    align-items: center;
    gap: 12px;
  }
  strong {
    flex: 1;
    min-width: 0;
    font: 800 28px/1 var(--font-display);
    overflow-wrap: anywhere;
  }
  ul {
    max-height: 260px;
    margin: 8px 0 10px;
    padding: 0;
    overflow-y: auto;
    list-style: none;
  }
  li + li {
    margin-top: 6px;
  }
  /* A template is something to press, not a line of text */
  li button {
    display: block;
    box-sizing: border-box;
    width: 100%;
    min-height: 44px;
    padding: 6px 12px;
    border: 2px solid var(--field-border);
    border-radius: 10px;
    font: inherit;
    text-align: left;
    color: inherit;
    background: none;
    cursor: pointer;
  }
  li button:hover {
    background: var(--hover);
  }
  .title {
    display: block;
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  small {
    display: block;
    font-size: 13px;
    color: var(--text-2);
  }
  .title::after {
    content: "›";
    float: right;
    margin-left: 8px;
  }
  .none {
    padding: 10px 4px;
  }
  .error {
    margin: 4px 0 0;
    font-weight: 600;
    color: var(--error);
  }
  .error:empty {
    margin: 0;
  }
</style>
