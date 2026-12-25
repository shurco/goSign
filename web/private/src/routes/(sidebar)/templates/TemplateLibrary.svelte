<script lang="ts">
  import { onMount, tick } from "svelte";
  import { goto } from "$app/navigation";
  import { page } from "$app/state";
  import { t } from "@/i18n/index.svelte";
  import Button from "@/components/ui/Button.svelte";
  import SvgIcon from "@/components/SvgIcon.svelte";
  import ResourceTable from "@/components/common/ResourceTable.svelte";
  import { apiDelete, apiGet, apiPost } from "@/services/api";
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
      formatter: (value: unknown): string => (value ? formatDate(value as string) : "")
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

  // Methods
  let loadTemplatesPromise: Promise<void> | null = null;

  const loadFolders = async () => {
    try {
      const response = await apiGet("/templates/folders");

      if (response && response.data) {
        // API returns: { success: true, message: "folders", data: [...TemplateFolder] }
        const result = response.data;
        if (Array.isArray(result)) {
          folders = result as TemplateFolder[];
        } else if (result.folders && Array.isArray(result.folders)) {
          folders = result.folders as TemplateFolder[];
        } else {
          folders = [];
        }
      } else {
        console.warn("Failed to load folders from API:", response);
        folders = [];
      }

      if (!Array.isArray(folders)) {
        folders = [];
      }
    } catch (error) {
      console.error("Failed to load folders:", error);
      folders = [];
    }
  };

  const loadTemplates = async () => {
    // Prevent multiple simultaneous loads
    if (loading || loadTemplatesPromise) {
      return loadTemplatesPromise || Promise.resolve();
    }

    loading = true;
    loadTemplatesPromise = (async () => {
      try {
        // Load folders and templates in parallel
        await Promise.all([loadFolders(), loadTemplatesData()]);
      } finally {
        loading = false;
        loadTemplatesPromise = null;
      }
    })();

    return loadTemplatesPromise;
  };

  const loadTemplatesData = async () => {
    try {
      // Build query parameters
      // eslint-disable-next-line svelte/prefer-svelte-reactivity -- transient local value, never stored in reactive state
      const params = new URLSearchParams();
      if (searchQuery) {
        params.append("query", searchQuery);
      }
      if (selectedCategory) {
        params.append("category", selectedCategory);
      }
      params.append("sort_by", sortBy === "name" ? "name" : sortBy === "created_at" ? "created_at" : "updated_at");
      params.append("sort_order", "desc");
      params.append("limit", "100"); // Load all templates (max 100)
      params.append("offset", "0");

      const queryString = params.toString();
      const endpoint = `/templates/search${queryString ? `?${queryString}` : ""}`;

      const response = await apiGet(endpoint);

      if (response && response.data) {
        // API returns: { success: true, message: "templates", data: { templates: [...], total: number, ... } }
        const result = response.data;
        if (result.templates && Array.isArray(result.templates)) {
          templates = result.templates as Template[];
        } else if (Array.isArray(result)) {
          // Fallback if API returns array directly
          templates = result as Template[];
        } else {
          templates = [];
        }
      } else {
        // API returned unsuccessful response
        console.warn("Failed to load templates from API:", response);
        templates = [];
      }

      // Ensure templates is always an array
      if (!Array.isArray(templates)) {
        templates = [];
      }
    } catch (error) {
      console.error("Failed to load templates:", error);
      // Show empty list instead of mock data
      templates = [];
    }
  };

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

  const formatDate = (date: string | Date) => {
    return new Date(date).toLocaleDateString();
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
        await loadTemplates();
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

  const openCreatedTemplate = async (templateId: string) => {
    await loadTemplates();
    goto(`/templates/${templateId}/edit`);
  };

  const showMovedTemplate = async (folderId: string | null) => {
    await Promise.all([loadTemplates(), loadFolders()]);

    // If moved to a folder, navigate to that folder to show the moved template
    selectedFolderId = folderId;
    goto(folderId ? `/templates/${folderId}/folder` : "/templates");
  };

  // Lifecycle
  let hasLoadedOnce = false;

  onMount(() => {
    loadTemplates().then(() => {
      hasLoadedOnce = true;
    });
  });

  // Reload templates when component is activated (reused by router)
  // Only reload if we haven't loaded yet or data might be stale
  $effect(() => {
    const path = page.url.pathname;
    if (
      (path === "/templates" || path.match(/^\/templates\/[^/]+\/folder$/)) &&
      (!hasLoadedOnce || templates.length === 0)
    ) {
      void tick().then(() => {
        loadTemplates();
      });
    }
  });

  // Reload templates when navigating to this page via router
  // Only if component is reused and data is empty or stale
  let previousPath = $state<string | null>(null);

  $effect(() => {
    const newPath = page.url.pathname;
    const oldPath = previousPath;
    previousPath = newPath;

    if (oldPath === null) {
      return;
    }

    // Only reload if navigating TO this page (not from it) and we need fresh data
    if ((newPath === "/templates" || newPath.match(/^\/templates\/[^/]+\/folder$/)) && oldPath !== newPath) {
      // Only reload if data is empty or component was reused
      if (templates.length === 0 || !hasLoadedOnce) {
        void tick().then(() => {
          setTimeout(() => {
            if (newPath === page.url.pathname && !loading) {
              loadTemplates().then(() => {
                hasLoadedOnce = true;
              });
            }
          }, 50);
        });
      }
    }
  });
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
  <ResourceTable
    data={libraryItems}
    {columns}
    isLoading={loading}
    searchable={false}
    emptyMessage={t("templates.noItemsFound")}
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

  <CreateFolderModal bind:open={showCreateFolderModal} onSaved={loadFolders} />
  <RenameFolderModal bind:open={showRenameFolderModal} folder={folderToRename} onSaved={loadFolders} />
  <CreateTemplateModal bind:open={showCreateTemplateModal} onCreated={openCreatedTemplate} />
  <EditTemplateModal bind:open={showEditTemplateModal} template={templateToEdit} onSaved={loadTemplates} />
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
  />
{/snippet}
