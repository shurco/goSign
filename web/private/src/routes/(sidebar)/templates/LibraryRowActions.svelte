<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import SvgIcon from "@/components/SvgIcon.svelte";
  import type { Template, TemplateFolder } from "@/models";
  import type { LibraryItem } from "./library-items";

  interface Props {
    item: LibraryItem;
    onRenameFolder: (folder: TemplateFolder) => void;
    onDeleteFolder: (folder: TemplateFolder) => void;
    onToggleFavorite: (template: Template) => void;
    onMoveTemplate: (template: Template) => void;
    onOpenEditor: (template: Template) => void;
    onEditTemplate: (template: Template) => void;
    onCopyTemplate: (template: Template) => void;
    onDeleteTemplate: (template: Template) => void;
    /** A copy is being made: a second click would make another one. */
    copying: boolean;
  }

  let {
    item,
    onRenameFolder,
    onDeleteFolder,
    onToggleFavorite,
    onMoveTemplate,
    onOpenEditor,
    onEditTemplate,
    onCopyTemplate,
    onDeleteTemplate,
    copying
  }: Props = $props();
</script>

<div class="flex items-center justify-end gap-2">
  <!-- No actions for parent navigation -->
  {#if item.type === "folder"}
    <!-- Folder actions -->
    <button
      class="cursor-pointer rounded-full p-1.5 text-gray-400 transition-colors hover:text-gray-600"
      title={t("templates.renameFolder")}
      onclick={(e) => {
        e.stopPropagation();
        onRenameFolder(item.data as TemplateFolder);
      }}
    >
      <SvgIcon name="settings" class="h-5 w-5 stroke-[2]" />
    </button>
    <button
      class="cursor-pointer rounded-full p-1.5 text-gray-400 transition-colors hover:text-red-600"
      title={t("templates.deleteFolder")}
      onclick={(e) => {
        e.stopPropagation();
        onDeleteFolder(item.data as TemplateFolder);
      }}
    >
      <SvgIcon name="trash-x" class="h-5 w-5 stroke-[2]" />
    </button>
  {:else if item.type === "template"}
    <!-- Template actions -->
    <button
      class="cursor-pointer rounded-full p-1.5 text-gray-400 transition-colors hover:text-yellow-600"
      title={(item.data as Template).is_favorite ? t("templates.removeFavorite") : t("templates.addFavorite")}
      onclick={(e) => {
        e.stopPropagation();
        onToggleFavorite(item.data as Template);
      }}
    >
      <SvgIcon
        name={(item.data as Template).is_favorite ? "star-solid" : "star"}
        class="h-5 w-5 stroke-[2] {(item.data as Template).is_favorite ? 'text-yellow-500' : ''}"
      />
    </button>
    <button
      class="cursor-pointer rounded-full p-1.5 text-gray-400 transition-colors hover:text-gray-600"
      title={t("templates.moveToFolder")}
      onclick={(e) => {
        e.stopPropagation();
        onMoveTemplate(item.data as Template);
      }}
    >
      <SvgIcon name="folder" class="h-5 w-5 stroke-[2]" />
    </button>
    <button
      class="cursor-pointer rounded-full p-1.5 text-gray-400 transition-colors hover:text-blue-600"
      title="Open editor"
      onclick={(e) => {
        e.stopPropagation();
        onOpenEditor(item.data as Template);
      }}
    >
      <SvgIcon name="pencil" class="h-5 w-5 stroke-[2]" />
    </button>
    <button
      class="cursor-pointer rounded-full p-1.5 text-gray-400 transition-colors hover:text-gray-600"
      title={t("templates.editTemplate")}
      onclick={(e) => {
        e.stopPropagation();
        onEditTemplate(item.data as Template);
      }}
    >
      <SvgIcon name="settings" class="h-5 w-5 stroke-[2]" />
    </button>
    <button
      class="cursor-pointer rounded-full p-1.5 text-gray-400 transition-colors hover:text-gray-600 disabled:cursor-wait"
      title={t("templates.copyTemplate")}
      disabled={copying}
      onclick={(e) => {
        e.stopPropagation();
        onCopyTemplate(item.data as Template);
      }}
    >
      <SvgIcon name="copy" class="h-5 w-5 stroke-[2]" />
    </button>
    <button
      class="cursor-pointer rounded-full p-1.5 text-gray-400 transition-colors hover:text-red-600"
      title={t("template.delete")}
      onclick={(e) => {
        e.stopPropagation();
        onDeleteTemplate(item.data as Template);
      }}
    >
      <SvgIcon name="trash-x" class="h-5 w-5 stroke-[2]" />
    </button>
  {/if}
</div>
