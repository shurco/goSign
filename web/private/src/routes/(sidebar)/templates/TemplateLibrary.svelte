<script lang="ts">
  import { onMount } from "svelte";
  import { goto } from "$app/navigation";
  import { page } from "$app/state";
  import { t } from "@/i18n/index.svelte";
  import Alert from "@/components/ui/Alert.svelte";
  import Button from "@/components/ui/Button.svelte";
  import SvgIcon from "@/components/SvgIcon.svelte";
  import ResourceTable from "@/components/common/ResourceTable.svelte";
  import { apiDelete, apiPost, loadErrorText } from "@/services/api";
  import { loadFolders, loadTemplates } from "@/services/templates";
  import { formatDate } from "@/utils/time";
  import type { Template, TemplateFolder } from "@/models";
  import CreateFolderModal from "./CreateFolderModal.svelte";
  import CreateTemplateModal from "./CreateTemplateModal.svelte";
  import EditTemplateModal from "./EditTemplateModal.svelte";
  import LibraryRowActions from "./LibraryRowActions.svelte";
  import MoveTemplateModal from "./MoveTemplateModal.svelte";
  import RenameFolderModal from "./RenameFolderModal.svelte";
  import { buildLibraryItems, type LibraryItem } from "./library-items";

  // Data
  let templates = $state<Template[]>([]);
  let folders = $state<TemplateFolder[]>([]);
  let loading = $state(false);
  let loaded = $state(false);
  let loadError = $state("");
  let selectedFolderId = $state<string | null>(null);

  // Modals
  let showCreateFolderModal = $state(false);
  let showCreateTemplateModal = $state(false);
  let showRenameFolderModal = $state(false);
  let showMoveTemplateModal = $state(false);
  let showEditTemplateModal = $state(false);
  let folderToRename = $state<TemplateFolder | null>(null);
  let templateToMove = $state<Template | null>(null);
  let templateToEdit = $state<Template | null>(null);

  // Filters and search
  let searchQuery = $state("");
  let selectedCategory = $state("");
  let sortBy = $state("name");

  // Table columns
  const columns = $derived([
    { key: "name", label: t("templates.templateName"), sortable: true },
    { key: "category", label: t("templates.category"), sortable: true },
    { key: "signers", label: t("templates.signers"), sortable: true },
    {
      key: "created_at",
      label: t("submissions.created"),
      sortable: true,
      formatter: (value: unknown): string => formatDate(value as string)
    }
  ]);

  // Mock data removed - always use real API data

  // Unified list of folders and templates
  const libraryItems = $derived(
    buildLibraryItems({
      templates,
      folders,
      folderId: selectedFolderId,
      query: searchQuery,
      category: selectedCategory,
      sortBy
    })
  );

  // The folder of the address is deleted or belongs to another organization
  const folderMissing = $derived(loaded && !!selectedFolderId && !folders.some((f) => f.id === selectedFolderId));

  // Sync selectedFolderId from URL only when the path actually changes (avoids race on folder click)
  let lastSyncedPath = $state<string | null>(null);
  $effect(() => {
    const path = page.url.pathname;
    if (path === lastSyncedPath) {
      return;
    }
    lastSyncedPath = path;

    const folderId = page.params.id;
    if (path.match(/^\/templates\/[^/]+\/folder$/) && folderId) {
      selectedFolderId = folderId as string;
    } else if (path === "/templates") {
      selectedFolderId = null;
    }
  });

  // Loads everything again after every change, also while another load is running: that one may
  // have started before the change, so only the last one counts.
  let lastLoad = 0;

  const loadLibrary = async () => {
    const load = ++lastLoad;
    loading = true;
    try {
      const library = await Promise.all([loadFolders(), loadTemplates()]);
      if (load === lastLoad) {
        [folders, templates] = library;
        loaded = true;
        loadError = "";
      }
    } catch (error) {
      console.error("Failed to load the template library:", error);
      if (load === lastLoad) {
        loadError = loadErrorText(error);
      }
    } finally {
      if (load === lastLoad) {
        loading = false;
      }
    }
  };

  onMount(loadLibrary);

  const openTemplateView = (template: Template) => {
    // Open read-only view in a new tab/window
    const href = `/templates/${template.id}/view`;
    window.open(href, "_blank", "noopener,noreferrer");
  };

  const openTemplateEditor = (template: Template) => {
    // Open template editor in the current tab
    goto(`/templates/${template.id}/edit`);
  };

  const editTemplate = (template: Template) => {
    // Open edit modal for name and category
    templateToEdit = template;
    showEditTemplateModal = true;
  };

  const viewFolder = (folder: TemplateFolder) => {
    selectedFolderId = folder.id;
    goto(`/templates/${folder.id}/folder`);
  };

  const goBackToParent = () => {
    selectedFolderId = null;
    goto("/templates");
  };

  const toggleFavorite = async (template: Template) => {
    try {
      if (template.is_favorite) {
        // Remove from favorites
        const response = await apiDelete(`/templates/favorites/${template.id}`);
        if (response && (response.data || response.message)) {
          template.is_favorite = false;
          // Update in templates array
          const index = templates.findIndex((t) => t.id === template.id);
          if (index !== -1) {
            templates[index].is_favorite = false;
          }
        }
      } else {
        // Add to favorites
        const response = await apiPost("/templates/favorites", {
          template_id: template.id
        });
        if (response && (response.data || response.message)) {
          template.is_favorite = true;
          // Update in templates array
          const index = templates.findIndex((t) => t.id === template.id);
          if (index !== -1) {
            templates[index].is_favorite = true;
          }
        }
      }
    } catch (error: any) {
      console.error("Failed to toggle favorite:", error);
      const errorMessage = error?.message || "Failed to update favorite status. Please try again.";
      alert(errorMessage);
    }
  };

  const translateCategory = (category: string): string => {
    if (!category) {
      return "";
    }
    // Map category values to translation keys
    const categoryMap: Record<string, string> = {
      business: "templates.business",
      legal: "templates.legal",
      personal: "templates.personal",
      education: "templates.education"
    };

    const translationKey = categoryMap[category.toLowerCase()];
    if (translationKey) {
      return t(translationKey);
    }
    // Fallback to original category if no translation found
    return category;
  };

  const renameFolder = (folder: TemplateFolder) => {
    folderToRename = folder;
    showRenameFolderModal = true;
  };

  const deleteFolder = async (folder: TemplateFolder) => {
    if (!confirm(t("templates.deleteFolderConfirm", { name: folder.name }))) {
      return;
    }

    try {
      const response = await apiDelete(`/templates/folders/${folder.id}`);
      if (response && response.data) {
        // The templates of the folder are in the root now
        await loadLibrary();
        // If deleted folder was selected, reset selection
        if (selectedFolderId === folder.id) {
          selectedFolderId = null;
        }
      }
    } catch (error) {
      console.error("Failed to delete folder:", error);
      alert(t("templates.deleteFolderError"));
    }
  };

  const showMoveModal = (template: Template) => {
    templateToMove = template;
    showMoveTemplateModal = true;
  };

  let copying = $state(false);

  const copyTemplate = async (template: Template) => {
    copying = true;
    try {
      // The server takes a name of up to 255 characters, with the word that marks the copy.
      const name = [...template.name].slice(0, 230).join("");
      await apiPost(`/templates/${template.id}/copy`, { name: t("templates.copyName", { name }) });
      await loadLibrary();
    } catch (error) {
      console.error("Failed to copy template:", error);
      alert(t("templates.copyTemplateError"));
    } finally {
      copying = false;
    }
  };

  const deleteTemplate = async (template: Template) => {
    if (!confirm(t("templates.deleteTemplateConfirm", { name: template.name }))) {
      return;
    }

    try {
      await apiDelete(`/templates/${template.id}`);
    } catch (error) {
      console.error("Failed to delete template:", error);
      alert(t("templates.deleteTemplateError"));
    }
    await loadLibrary();
  };

  const showMovedTemplate = async (folderId: string | null) => {
    await loadLibrary();

    // If moved to a folder, navigate to that folder to show the moved template
    selectedFolderId = folderId;
    goto(folderId ? `/templates/${folderId}/folder` : "/templates");
  };
</script>

<div class="template-library">
  <!-- Header -->
  <div class="page-header">
    <div>
      <h1>{t("templates.title")}</h1>
      <p class="page-subtitle">{t("templates.description")}</p>
    </div>
    <div class="page-actions">
      <Button variant="ghost" onclick={() => (showCreateFolderModal = true)}>
        <SvgIcon name="folder" class="h-4 w-4" />
        {t("templates.newFolder")}
      </Button>
      <Button variant="primary" onclick={() => (showCreateTemplateModal = true)}>
        <SvgIcon name="plus" class="h-4 w-4" />
        {t("templates.newTemplate")}
      </Button>
    </div>
  </div>

  <!-- Search and Filters (twing-m toolbar) -->
  <div class="toolbar">
    <div class="search-box">
      <span class="search-icon-wrap"><SvgIcon name="search" width="14" height="14" /></span>
      <input type="text" class="search-input" bind:value={searchQuery} placeholder={t("templates.searchTemplates")} />
    </div>

    <select class="tb-select" bind:value={selectedCategory}>
      <option value="">{t("templates.allCategories")}</option>
      <option value="business">{t("templates.business")}</option>
      <option value="legal">{t("templates.legal")}</option>
      <option value="personal">{t("templates.personal")}</option>
      <option value="education">{t("templates.education")}</option>
    </select>

    <select class="tb-select" bind:value={sortBy}>
      <option value="name">{t("templates.sortByName")}</option>
      <option value="created_at">{t("templates.sortByDate")}</option>
      <option value="usage">{t("templates.mostUsed")}</option>
    </select>
  </div>

  <!-- Templates and Folders Table -->
  {#if loadError}
    <Alert variant="error" class="mb-4">{loadError}</Alert>
  {/if}
  {#if loaded || !loadError}
    <ResourceTable
      data={folderMissing ? [] : libraryItems}
      {columns}
      isLoading={loading && libraryItems.length === 0}
      searchable={false}
      emptyMessage={t(folderMissing ? "errors.notFound" : "templates.noItemsFound")}
      showEdit={false}
      showDelete={false}
      idKey="id"
      cellSnippets={{
        name: cellName,
        category: cellCategory,
        signers: cellSigners,
        created_at: cellCreatedAt
      }}
      actions={rowActions}
    />
  {/if}

  <CreateFolderModal bind:open={showCreateFolderModal} onSaved={loadLibrary} />
  <RenameFolderModal bind:open={showRenameFolderModal} folder={folderToRename} onSaved={loadLibrary} />
  <CreateTemplateModal bind:open={showCreateTemplateModal} onCreated={openTemplateEditor} />
  <EditTemplateModal bind:open={showEditTemplateModal} template={templateToEdit} onSaved={loadLibrary} />
  <MoveTemplateModal
    bind:open={showMoveTemplateModal}
    template={templateToMove}
    {folders}
    onMoved={showMovedTemplate}
  />
</div>

{#snippet cellName(item: unknown, _value: string)}
  {@const libItem = item as LibraryItem}
  <div class="flex items-center gap-2">
    {#if libItem.type === "folder"}
      <SvgIcon name="folder" class="h-4 w-4 flex-shrink-0 text-blue-500" />
    {:else if libItem.type === "template"}
      <SvgIcon name="document" class="h-4 w-4 flex-shrink-0 text-gray-400" />
    {/if}
    {#if libItem.type === "parent"}
      <button class="cursor-pointer text-left font-medium text-gray-700 hover:text-blue-600" onclick={goBackToParent}>
        /..{libItem.folderName ? ` (${libItem.folderName})` : ""}
      </button>
    {:else}
      <button
        class="cursor-pointer text-left font-medium text-gray-900 hover:text-blue-600"
        onclick={() =>
          libItem.type === "folder"
            ? viewFolder(libItem.data as TemplateFolder)
            : openTemplateView(libItem.data as Template)}
      >
        {libItem.type === "folder" ? (libItem.data as TemplateFolder).name : (libItem.data as Template).name}
      </button>
    {/if}
  </div>
{/snippet}

{#snippet cellCategory(item: unknown, _value: string)}
  {@const libItem = item as LibraryItem}
  {#if libItem.type === "template" && (libItem.data as Template).category}
    <span class="inline-flex items-center rounded-full bg-gray-100 px-2.5 py-0.5 text-xs font-medium text-gray-800">
      {translateCategory((libItem.data as Template).category!)}
    </span>
  {:else if libItem.type !== "parent"}
    <span class="text-sm text-gray-400">—</span>
  {/if}
{/snippet}

{#snippet cellSigners(item: unknown, _value: string)}
  {@const libItem = item as LibraryItem}
  {#if libItem.type === "template"}
    <span class="text-sm text-gray-600">
      {(libItem.data as Template).submitter_count ?? (libItem.data as Template).submitters?.length ?? 0}
    </span>
  {:else if libItem.type !== "parent"}
    <span class="text-sm text-gray-400">—</span>
  {/if}
{/snippet}

{#snippet cellCreatedAt(item: unknown, _value: string)}
  {@const libItem = item as LibraryItem}
  {#if libItem.type === "template"}
    <span class="text-sm text-gray-500">
      {formatDate((libItem.data as Template).created_at)}
    </span>
  {:else if libItem.type !== "parent"}
    <span class="text-sm text-gray-400">—</span>
  {/if}
{/snippet}

{#snippet rowActions(item: unknown)}
  <LibraryRowActions
    item={item as LibraryItem}
    onRenameFolder={renameFolder}
    onDeleteFolder={deleteFolder}
    onToggleFavorite={toggleFavorite}
    onMoveTemplate={showMoveModal}
    onOpenEditor={openTemplateEditor}
    onEditTemplate={editTemplate}
    onCopyTemplate={copyTemplate}
    onDeleteTemplate={deleteTemplate}
    {copying}
  />
{/snippet}
