<script lang="ts">
  import { tick } from "svelte";
  import { t } from "@/i18n/index.svelte";
  import FormModal from "@/components/common/FormModal.svelte";
  import Input from "@/components/ui/Input.svelte";
  import { apiPut } from "@/services/api";
  import type { TemplateFolder } from "@/models";

  interface Props {
    open: boolean;
    folder: TemplateFolder | null;
    onSaved: () => Promise<void>;
  }

  let { open = $bindable(), folder, onSaved }: Props = $props();

  let modal: ReturnType<typeof FormModal> | undefined = $state();

  const handleRenameFolder = async (formData: Record<string, unknown>) => {
    if (!folder) {
      return;
    }

    const name = formData.name as string;
    if (!name || name.trim() === "") {
      return;
    }

    try {
      const response = await apiPut(`/templates/folders/${folder.id}`, {
        name: name.trim()
      });
      if (response && response.data) {
        open = false;
        await onSaved();
      }
    } catch (error) {
      console.error("Failed to rename folder:", error);
      alert(t("templates.renameFolderError"));
    }
  };

  // Watch for rename modal opening to initialize form
  $effect(() => {
    const renamed = folder;
    const modalRef = modal;
    if (open && renamed && modalRef) {
      void tick().then(() => {
        if (modalRef.setFormData) {
          modalRef.setFormData({ name: renamed.name });
        }
      });
    }
  });
</script>

<FormModal
  bind:this={modal}
  bind:open
  title={t("templates.renameFolder")}
  submitText={t("templates.renameFolderButton")}
  onSubmitEvent={handleRenameFolder}
>
  {#snippet children(formData)}
    <div class="space-y-4">
      <div>
        <label for="renameFolderName" class="mb-1 block text-sm font-medium text-gray-700">
          {t("templates.folderName")}
        </label>
        <Input
          id="renameFolderName"
          value={(formData.name as string) || ""}
          placeholder={t("templates.enterFolderName")}
          class="w-full"
          oninput={(e) => {
            formData.name = String(e.currentTarget.value);
          }}
        />
      </div>
    </div>
  {/snippet}
</FormModal>
