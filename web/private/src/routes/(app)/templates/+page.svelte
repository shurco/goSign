<script lang="ts">
  import { onMount, tick } from "svelte";
  import { goto } from "$app/navigation";
  import { page } from "$app/state";
  import SampleBand from "@/components/documents/SampleBand.svelte";
  import { t } from "@/i18n/index.svelte";
  import type { Template } from "@/models";
  import { useCurrentUser } from "@/composables/useCurrentUser.svelte";
  import { useShell } from "@/composables/useShell.svelte";
  import FolderNameForm from "@/components/templates/FolderNameForm.svelte";
  import FolderRow from "@/components/templates/FolderRow.svelte";
  import { createLibrary } from "@/components/templates/library.svelte";
  import PdfDrop from "@/components/templates/PdfDrop.svelte";
  import TemplateCreate from "@/components/templates/TemplateCreate.svelte";
  import TemplatePanel from "@/components/templates/TemplatePanel.svelte";
  import TemplateRow from "@/components/templates/TemplateRow.svelte";
  import TemplatesHead from "@/components/templates/TemplatesHead.svelte";
  import TemplatesToolbar from "@/components/templates/TemplatesToolbar.svelte";
  import {
    featuredTemplate,
    folderOf,
    listTemplates,
    matchesName,
    readView,
    viewHref,
    type View
  } from "@/components/templates/view";
  import Band from "@/ui/Band.svelte";
  import Button from "@/ui/Button.svelte";
  import FileDrop from "@/ui/FileDrop.svelte";
  import { pdfRefusal } from "@/utils/file";

  const library = createLibrary();
  const currentUser = useCurrentUser();

  const view = $derived(readView(page.url.searchParams));
  const folder = $derived(library.folders.find((item) => item.id === view.folder));
  // The folder of the address is deleted or belongs to another organization
  const missing = $derived(library.loaded && !!view.folder && !folder);
  // A search looks through everything, so the folder of the address steps aside
  const headFolder = $derived(view.q ? undefined : folder);
  const folderRows = $derived(
    view.folder && !view.q ? [] : library.folders.filter((item) => matchesName(item.name, view.q))
  );
  const rows = $derived(missing ? [] : listTemplates(library.templates, library.folders, view));
  const nothing = $derived(library.loaded && !library.templates.length && !library.folders.length);

  // The form of a new template
  let creating = $state(false);
  let name = $state("");
  let file = $state<File | null>(null);
  /** Why a chosen file was not taken */
  let refused = $state("");
  let addingFolder = $state(false);

  const featured = $derived(view.folder || view.q || view.category ? undefined : featuredTemplate(library.templates));

  onMount(() => void library.load());

  useShell(() => ({
    tone: creating || refused ? "yellow" : headFolder ? "ink" : featured ? "lilac" : "plain",
    action: currentUser.canCreate
      ? { label: t("library.new"), short: t("library.newShort"), onclick: startTemplate }
      : null,
    back: view.folder ? { href: "/templates", label: t("shell.templates") } : undefined
  }));

  /** Changes the address, which keeps what the screen shows. `replace` leaves no step for "Back". */
  function go(patch: Partial<View>, replace = false): Promise<void> {
    return goto(viewHref({ ...view, ...patch }), { replaceState: replace, keepFocus: true, noScroll: true });
  }

  function startTemplate(): void {
    if (!creating) {
      name = "";
      file = null;
      creating = true;
    }
  }

  function take(chosen: File): void {
    refused = pdfRefusal(chosen) ?? "";
    if (!refused) {
      startTemplate();
      name ||= chosen.name.replace(/\.pdf$/i, "").slice(0, 255);
      file = chosen;
    }
  }

  function move(id: string, folderId: string): void {
    const template = library.templates.find((item) => item.id === id);
    if (template && folderOf(template, library.folders) !== folderId) {
      void library.move(template, folderId);
    }
  }

  const countIn = (folderId: string) =>
    library.templates.filter((template) => folderOf(template, library.folders) === folderId).length;

  async function close(id: string): Promise<void> {
    await go({ open: "" }, true);
    await tick();
    document.getElementById(`template-${id}`)?.focus();
  }

  async function closeFolderForm(): Promise<void> {
    addingFolder = false;
    await tick();
    document.getElementById("new-folder")?.focus();
  }

  /** The featured template may lie in a folder: the list has to show it */
  function reveal(template: Template): void {
    go({ folder: folderOf(template, library.folders), open: template.id });
  }
</script>

<svelte:head>
  <title>{t("templates.title")} · goSign</title>
</svelte:head>

<PdfDrop enabled={currentUser.canCreate} onfile={take} />

<div class="ui">
  {#if refused}
    <Band tone="yellow">
      <div class="refused">
        <p role="alert">{refused}</p>
        <Button kind="small" onclick={() => (refused = "")}>{t("common.close")}</Button>
      </div>
    </Band>
  {/if}

  {#if creating}
    <TemplateCreate
      bind:name
      bind:file
      folder={folder?.id ?? ""}
      onfile={take}
      onclose={() => {
        creating = false;
        refused = "";
      }}
      oncreated={(id) => void goto(`/templates/${id}/edit`)}
    />
  {:else}
    <TemplatesHead
      folder={headFolder}
      {featured}
      count={countIn(view.folder)}
      canCreate={currentUser.canCreate}
      onopen={reveal}
      ondroptemplate={(id) => move(id, "")}
    />
  {/if}

  {#if library.loadError}
    <Band tone="red">
      <p class="message" role="alert">{library.loadError}</p>
    </Band>
  {/if}

  {#if missing}
    <div class="empty">
      <h2>{t("errors.notFound")}</h2>
      <p><a href="/templates">{t("library.allTemplates")}</a></p>
    </div>
  {:else if library.loaded}
    <TemplatesToolbar
      {view}
      canCreate={currentUser.canCreate}
      onchange={go}
      onnewfolder={() => {
        addingFolder = true;
        if (view.folder || view.q) {
          go({ folder: "", q: "", open: "" });
        }
      }}
    />

    <ul>
      {#if addingFolder && !view.folder}
        <li class="new-folder">
          <FolderNameForm onsave={library.createFolder} onclose={closeFolderForm} />
        </li>
      {/if}
      {#each folderRows as item (item.id)}
        <FolderRow
          folder={item}
          count={countIn(item.id)}
          href={viewHref({ ...view, folder: item.id, q: "", open: "" })}
          canCreate={currentUser.canCreate}
          onrename={(name) => library.renameFolder(item, name)}
          ondelete={() => library.removeFolder(item)}
          ondroptemplate={(id) => move(id, item.id)}
        />
      {/each}
      {#each rows as template (template.id)}
        {#if template.id === view.open}
          <TemplatePanel
            {template}
            {library}
            canCreate={currentUser.canCreate}
            onclose={() => close(template.id)}
            oncopy={(id) => go({ open: id }, true)}
          />
        {:else}
          <TemplateRow
            {template}
            folderName={view.q ? library.folders.find((item) => item.id === template.folder_id)?.name : undefined}
            canCreate={currentUser.canCreate}
            onopen={() => go({ open: template.id }, true)}
            onfavorite={() => void library.toggleFavorite(template)}
          />
        {/if}
      {/each}
    </ul>

    {#if nothing}
      <div class="empty">
        <h2>{t("library.emptyAll")}</h2>
        {#if currentUser.canCreate}
          <p>{t("library.emptyAllHint")}</p>
          <FileDrop accept=".pdf" label={t("library.chooseFile")} onfile={take} />
        {/if}
      </div>
      {#if currentUser.canCreate}
        <SampleBand />
      {/if}
    {:else if !rows.length && !folderRows.length}
      <div class="empty">
        <h2>{t("library.empty")}</h2>
        <p>{t(view.q || view.category ? "library.emptyFilter" : "library.emptyFolder")}</p>
        {#if currentUser.canCreate}
          <Button onclick={startTemplate}>{t("library.new")}</Button>
        {/if}
      </div>
    {/if}
  {:else if !library.loadError}
    <p class="message">{t("common.loading")}</p>
  {/if}
</div>

<style>
  .ui {
    min-height: 100%;
    padding-bottom: 80px;
  }
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .new-folder {
    display: flex;
    padding-inline: var(--gutter);
    border-top: 1px solid var(--line);
  }
  .refused {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding-block: 12px;
  }
  .refused p,
  .empty p {
    margin: 0;
  }
  .message {
    margin: 0;
    padding: 14px var(--gutter);
  }
  .empty {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 14px;
    padding: var(--gutter);
  }
  .empty h2 {
    font-size: 44px;
  }
</style>
