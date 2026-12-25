<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import FormModal from "@/components/common/FormModal.svelte";
  import Input from "@/components/ui/Input.svelte";
  import { apiPost } from "@/services/api";

  interface Props {
    open: boolean;
    onSaved: () => Promise<void>;
  }

  let { open = $bindable(), onSaved }: Props = $props();

  const handleCreateFolder = async (formData: Record<string, unknown>) => {
    const name = (formData.name as string)?.trim();
    if (!name || name === "") {
      alert(t("templates.folderNameRequired"));
      return;
    }

    try {
      const response = await apiPost("/templates/folders", { name });
      // Backend returns {success: bool, message: string, data: any}
      // For 201 Created, success might be false (because code != 200), but data will be present
      if (response && (response.data || response.message)) {
        open = false;
        await onSaved();
      } else {
        console.error("Failed to create folder: unexpected response", response);
        alert(t("templates.createFolderUnexpectedError"));
      }
    } catch (error: any) {
      console.error("Failed to create folder:", error);
      const errorMessage = error?.message || t("templates.createFolderError");
      alert(errorMessage);
    }
  };
</script>

<FormModal
  bind:open
  title={t("templates.createFolder")}
  submitText={t("templates.createFolderButton")}
  onSubmitEvent={handleCreateFolder}
>
  {#snippet children(formData)}
    <div class="space-y-4">
      <div>
        <label for="createFolderName" class="mb-1 block text-sm font-medium text-gray-700">
          {t("templates.folderName")}
        </label>
        <Input
          id="createFolderName"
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
