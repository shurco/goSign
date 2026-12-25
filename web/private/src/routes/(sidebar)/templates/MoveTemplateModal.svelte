<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import FormModal from "@/components/common/FormModal.svelte";
  import Select from "@/components/ui/Select.svelte";
  import { apiPut } from "@/services/api";
  import type { Template, TemplateFolder } from "@/models";

  interface Props {
    open: boolean;
    template: Template | null;
    folders: TemplateFolder[];
    onMoved: (folderId: string | null) => Promise<void>;
  }

  let { open = $bindable(), template, folders, onMoved }: Props = $props();

  const handleMoveTemplate = async (formData: Record<string, unknown>) => {
    if (!template) {
      return;
    }

    // Get folder_id - null, empty string, or actual folder ID
    let folderId = formData.folder_id as string | null | undefined;
    // Convert null/undefined/empty string to empty string for backend
    if (!folderId || folderId === "null" || folderId === "") {
      folderId = "";
    }

    try {
      // Send empty string for root (null), or folder ID
      const response = await apiPut(`/templates/${template.id}/move`, {
        folder_id: folderId
      });
      // Check success or data presence
      if (response && (response.data || response.message)) {
        open = false;
        await onMoved(folderId || null);
      } else {
        console.error("Failed to move template: unexpected response", response);
        alert(t("templates.moveTemplateUnexpectedError"));
      }
    } catch (error: any) {
      console.error("Failed to move template:", error);
      const errorMessage = error?.message || t("templates.moveTemplateError");
      alert(errorMessage);
    }
  };
</script>

<FormModal
  bind:open
  title={t("templates.moveTemplate")}
  submitText={t("templates.moveTemplateButton")}
  onSubmitEvent={handleMoveTemplate}
>
  {#snippet children(formData)}
    <div class="space-y-4">
      <div>
        <label for="moveTemplateFolder" class="mb-1 block text-sm font-medium text-gray-700">
          {t("templates.selectFolder")}
        </label>
        <Select id="moveTemplateFolder" bind:value={formData.folder_id} class="w-full">
          <option value="">{t("templates.rootFolder")}</option>
          {#each folders as folder (folder.id)}
            <option value={folder.id}>{folder.name}</option>
          {/each}
        </Select>
      </div>
    </div>
  {/snippet}
</FormModal>
