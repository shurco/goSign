<!-- The editor of a template: pages on the left, the document in the middle, signers and fields on the right -->
<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { goto } from "$app/navigation";
  import { page as route } from "$app/state";
  import { MediaQuery } from "svelte/reactivity";
  import { t } from "@/i18n/index.svelte";
  import PdfDrop from "@/components/templates/PdfDrop.svelte";
  import Band from "@/ui/Band.svelte";
  import Button from "@/ui/Button.svelte";
  import FileDrop from "@/ui/FileDrop.svelte";
  import Dialog from "@/ui/Dialog.svelte";
  import { removeNow, removePageWithNotice } from "./actions";
  import { loadTemplate, type TemplateData } from "./api";
  import Canvas from "./Canvas.svelte";
  import EditorBar from "./EditorBar.svelte";
  import FieldLines from "./FieldLines.svelte";
  import { createFiles } from "./files.svelte";
  import GroupSettings from "./GroupSettings.svelte";
  import ImportBand from "./ImportBand.svelte";
  import ImportMark from "./ImportMark.svelte";
  import { createImportNote } from "./import-note.svelte";
  import { createValueEdit } from "./inline";
  import { onClipboard, onKey } from "./keyboard";
  import KeyHelp from "./KeyHelp.svelte";
  import FieldSettings from "./FieldSettings.svelte";
  import PageFields from "./PageFields.svelte";
  import PageRail from "./PageRail.svelte";
  import PageSheet from "./PageSheet.svelte";
  import PeoplePanel from "./PeoplePanel.svelte";
  import PhoneNotice from "./PhoneNotice.svelte";
  import Placement from "./Placement.svelte";
  import { createPlacing } from "./placing";
  import Recovery from "./Recovery.svelte";
  import { Screen } from "./screen.svelte";
  import { createSession } from "./session.svelte";
  import { createEditor } from "./state.svelte";
  import TryRules from "./TryRules.svelte";
  import TypeGrid from "./TypeGrid.svelte";
  import UndoBar from "./UndoBar.svelte";
  import { createUpload } from "./upload.svelte";

  // The page is made anew for another template, so the first value is the one that counts
  let { template }: { template: TemplateData } = $props();

  // svelte-ignore state_referenced_locally
  const { id, content, name, documents } = template;
  const editor = createEditor({ ...content, title: name });
  const screen = new Screen();
  const files = createFiles(documents ?? [], async () => (await loadTemplate(id)).documents ?? []);
  const imports = createImportNote(id, editor);
  const upload = createUpload(id, files, imports);
  // svelte-ignore state_referenced_locally
  const session = createSession(template, editor, files.replace);
  const { autosave } = session;
  const placing = createPlacing(editor, screen);
  const form = $derived(editor.form);
  // While an older copy waits for an answer, nothing changes the form: its changes would not be kept
  const clipboard = (event: ClipboardEvent) => session.offer || onClipboard(context, session.organization, event);
  const ratio = (pageId: string) => files.ratio(form.pages.find((page) => page.id === pageId)?.file_id ?? "");
  const values = createValueEdit(editor, screen);
  const context = { editor, screen, placing, values, ratio };
  const settings = $derived(form.fields.find((field) => field.id === screen.settings));

  // The send page sends here to the field that the server has refused
  const wanted = route.url.searchParams.get("field");
  if (wanted && editor.form.fields.some((field) => field.id === wanted)) {
    editor.select([wanted]);
    editor.show({ fieldId: wanted });
    screen.settings = wanted;
  }

  const phone = new MediaQuery("max-width: 767.98px");
  $effect.pre(() => {
    screen.narrow = phone.current;
  });

  $effect(() => {
    void editor.form;
    untrack(autosave.change);
  });
  // Leaving the screen does not lose the last second of changes
  onDestroy(() => autosave.close());

  /** Sending waits for the changes. If they are not written, the header tells why. */
  async function send(): Promise<void> {
    if (await autosave.flush()) {
      await goto(`/documents/new?template=${id}`);
    }
  }
</script>

<PdfDrop enabled={!session.offer} onfile={upload.take} />
<svelte:window
  onkeydown={(event) => {
    if (!session.offer) {
      values.cancel();
      onKey(context, event);
    }
  }}
  oncopy={clipboard}
  oncut={clipboard}
  onpaste={clipboard}
  ononline={autosave.online}
  onbeforeunload={(event) => autosave.dirty && event.preventDefault()}
  onpagehide={autosave.save}
/>
<svelte:document onvisibilitychange={() => document.visibilityState === "hidden" && autosave.save()} />

<div class="editor ui">
  <div inert={!!session.offer}>
    <EditorBar {editor} {screen} templateId={id} {autosave} onsend={send} />
  </div>
  <Recovery {session} />
  {#if screen.narrow}
    <div inert={!!session.offer}>
      <PhoneNotice onsend={send} />
    </div>
  {/if}

  {#if upload.error}
    <Band tone="yellow">
      <div class="refused">
        <p role="alert">{upload.error}</p>
        <Button kind="small" onclick={upload.dismiss}>{t("common.close")}</Button>
      </div>
    </Band>
  {/if}

  <div inert={!!session.offer}>
    <ImportBand {editor} {screen} {imports} />
  </div>

  <div class="body" inert={!!session.offer}>
    {#if form.pages.length}
      {#if !screen.narrow}
        <PageRail
          {editor}
          {screen}
          {files}
          uploading={upload.busy}
          onfile={upload.take}
          onremove={(pageId) => removePageWithNotice(editor, screen, pageId)}
        />
      {/if}
      <Canvas {editor} {screen}>
        <Placement {context}>{@render sheets()}</Placement>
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
    <!-- A phone has the types in a strip under the pages, where they are at hand for the next tap -->
    {#if screen.narrow && form.pages.length}
      <TypeGrid {screen} {placing} />
    {/if}
    <aside class="panel" inert={!form.pages.length}>
      <PeoplePanel {editor} {screen} />
      <FieldLines {editor} {screen} />
      {#if !screen.narrow}
        <TypeGrid {screen} {placing} />
      {/if}
      {#if screen.settings === "" && editor.selection.length > 1}
        <GroupSettings {editor} {screen} />
      {:else if settings}
        {#key settings.id}
          <FieldSettings {editor} {screen} field={settings} ratio={ratio(screen.currentPage)} />
        {/key}
      {/if}
    </aside>
  </div>

  <Dialog
    bind:open={() => !!screen.confirmRemoval, (open) => !open && (screen.confirmRemoval = null)}
    title={t("layout.removeTitle")}
    confirm={t("common.delete")}
    danger
    onconfirm={() => removeNow(editor, screen, screen.confirmRemoval!.ids, screen.confirmRemoval!.notice)}
  >
    <p>{t("layout.removeDependents", { count: screen.confirmRemoval?.count ?? 0 })}</p>
  </Dialog>
  {#if screen.trying}
    <TryRules {form} {files} onclose={() => (screen.trying = false)} />
  {/if}
  {#if screen.help}
    <KeyHelp onclose={() => (screen.help = false)} />
  {/if}
  <UndoBar {editor} removal={screen.removal} />
  <div class="unseen" aria-live="polite">{screen.spoken}</div>
</div>

{#snippet sheets()}
  {#each form.pages as page, index (page.id)}
    <PageSheet {page} number={index + 1} width={screen.pageWidth} {files}>
      <PageFields {editor} {screen} {page} />
      <ImportMark problem={imports.marked} pageId={page.id} />
    </PageSheet>
  {/each}
{/snippet}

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
    position: relative;
    display: flex;
    flex: none;
    flex-direction: column;
    width: clamp(288px, 23vw, 336px);
    min-height: 0;
  }
  @media (max-width: 767.98px) {
    .body {
      flex-direction: column;
    }
    .panel {
      width: 100%;
      height: 45%;
      overflow-y: auto;
    }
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
