<!-- The editor of a template: pages on the left, the document in the middle, signers and fields on the right -->
<script lang="ts">
  import { goto } from "$app/navigation";
  import { t } from "@/i18n/index.svelte";
  import PdfDrop from "@/components/templates/PdfDrop.svelte";
  import Band from "@/ui/Band.svelte";
  import Button from "@/ui/Button.svelte";
  import FileDrop from "@/ui/FileDrop.svelte";
  import { removePageWithNotice } from "./actions";
  import { loadTemplate, type TemplateData } from "./api";
  import Canvas from "./Canvas.svelte";
  import EditorBar from "./EditorBar.svelte";
  import FieldBox from "./FieldBox.svelte";
  import { createFiles } from "./files.svelte";
  import PageRail from "./PageRail.svelte";
  import PageSheet from "./PageSheet.svelte";
  import { Screen } from "./screen.svelte";
  import { createEditor } from "./state.svelte";
  import UndoBar from "./UndoBar.svelte";
  import { createUpload } from "./upload.svelte";

  // The page is made anew for another template, so the first value is the one that counts
  let { template }: { template: TemplateData } = $props();

  // svelte-ignore state_referenced_locally
  const { id, content, name, documents } = template;
  const editor = createEditor({ ...content, title: name });
  const screen = new Screen();
  const files = createFiles(documents ?? [], async () => (await loadTemplate(id)).documents ?? []);
  const upload = createUpload(id, editor, files);
  const form = $derived(editor.form);

  async function send(): Promise<void> {
    await goto(`/submissions?template=${id}`);
  }
</script>

<PdfDrop enabled onfile={upload.take} />

<div class="editor ui">
  <EditorBar {editor} {screen} templateId={id} status="" onsend={send} />

  {#if upload.error}
    <Band tone="yellow">
      <div class="refused">
        <p role="alert">{upload.error}</p>
        <Button kind="small" onclick={upload.dismiss}>{t("common.close")}</Button>
      </div>
    </Band>
  {/if}

  <div class="body">
    {#if form.pages.length}
      <PageRail
        {editor}
        {screen}
        {files}
        uploading={upload.busy}
        onfile={upload.take}
        onremove={(pageId) => removePageWithNotice(editor, screen, pageId)}
      />
      <Canvas {editor} {screen}>
        {#each form.pages as page, index (page.id)}
          <PageSheet {page} number={index + 1} width={screen.pageWidth} {files}>
            {#each form.fields as field (field.id)}
              {#each field.places as place, at (at)}
                {#if place.page_id === page.id}
                  <FieldBox {form} {field} {place} index={at} editable selected={editor.selection.includes(field.id)} />
                {/if}
              {/each}
            {/each}
          </PageSheet>
        {/each}
      </Canvas>
    {:else}
      <div class="empty">
        <FileDrop
          accept=".pdf"
          label={upload.busy ? t("templates.uploading") : t("library.chooseFile")}
          disabled={upload.busy}
          onfile={upload.take}
        />
      </div>
    {/if}
    <aside class="panel" inert={!form.pages.length}></aside>
  </div>

  <UndoBar {editor} removal={screen.removal} />
  <div class="unseen" aria-live="polite">{screen.spoken}</div>
</div>

<style>
  .editor {
    display: flex;
    flex-direction: column;
    height: 100%;
    overflow: hidden;
  }
  .body {
    display: flex;
    flex: 1;
    min-height: 0;
    background: var(--line);
  }
  .empty {
    flex: 1;
    padding: var(--gutter);
  }
  .panel {
    display: flex;
    flex: none;
    flex-direction: column;
    width: clamp(288px, 23vw, 336px);
    min-height: 0;
  }
  .refused {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding-block: 8px;
  }
  .refused p {
    margin: 0;
  }
</style>
