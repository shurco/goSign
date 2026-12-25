<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import FormModal from "@/components/common/FormModal.svelte";
  import Input from "@/components/ui/Input.svelte";
  import Select from "@/components/ui/Select.svelte";
  import SvgIcon from "@/components/SvgIcon.svelte";
  import { apiPost } from "@/services/api";
  import { fileToBase64Payload } from "@/utils/file";

  interface Props {
    open: boolean;
    onCreated: (templateId: string) => Promise<void>;
  }

  let { open = $bindable(), onCreated }: Props = $props();

  let modal: ReturnType<typeof FormModal> | undefined = $state();
  let templateFileInput = $state<HTMLInputElement | null>(null);
  let selectedFile = $state<File | null>(null);

  const handleFileSelect = (event: Event) => {
    const input = event.target as HTMLInputElement;
    if (input && input.files && input.files.length > 0) {
      const file = input.files[0];
      // Validate file type
      if (file.type === "application/pdf" || file.name.endsWith(".pdf")) {
        selectedFile = file;
      } else {
        alert(t("templates.invalidFileType"));
        if (input) {
          input.value = "";
        }
      }
    } else {
      selectedFile = null;
    }
  };

  const handleDrop = (event: DragEvent) => {
    event.preventDefault();
    if (event.dataTransfer && event.dataTransfer.files && event.dataTransfer.files.length > 0) {
      const file = event.dataTransfer.files[0];
      // Validate file type
      if (file.type === "application/pdf" || file.name.endsWith(".pdf")) {
        selectedFile = file;
        // Also update the input element
        if (templateFileInput) {
          const dataTransfer = new DataTransfer();
          dataTransfer.items.add(file);
          templateFileInput.files = dataTransfer.files;
        }
      } else {
        alert(t("templates.invalidFileType"));
      }
    }
  };

  const removeSelectedFile = () => {
    selectedFile = null;
    if (templateFileInput) {
      templateFileInput.value = "";
    }
  };

  const handleCancelCreateTemplate = () => {
    open = false;
    removeSelectedFile();
  };

  const handleCreateTemplate = async (formData: any): Promise<void> => {
    const templateName = (formData.name as string)?.trim() || t("templates.newTemplate");

    try {
      if (selectedFile) {
        // Create template from file
        const file = selectedFile;

        // Convert file to base64 (payload only)
        const base64String = await fileToBase64Payload(file);

        // Determine file type
        let fileType = "pdf";
        if (file.name.endsWith(".pdf")) {
          fileType = "pdf";
        } else if (file.name.endsWith(".html") || file.name.endsWith(".htm")) {
          fileType = "html";
        } else if (file.name.endsWith(".docx")) {
          fileType = "docx";
        }

        const response = await apiPost("/templates/from-file", {
          name: templateName,
          type: fileType,
          file_base64: base64String,
          description: ""
        });

        if (response && response.data) {
          let newTemplate = response.data;
          if (newTemplate && typeof newTemplate === "object" && "template" in newTemplate) {
            newTemplate = newTemplate.template;
          }

          const templateId =
            newTemplate?.id ||
            (newTemplate && typeof newTemplate === "object" && "id" in newTemplate ? newTemplate.id : null);

          if (templateId) {
            // Clean up
            removeSelectedFile();

            // Reset modal submitting state before closing
            if (modal) {
              modal.resetSubmitting();
            }

            // Close modal
            open = false;

            await onCreated(templateId);
          } else {
            console.error("Failed to get template ID from response:", response);
            const errorMsg = t("templates.createTemplateError");
            alert(errorMsg);
            if (modal) {
              modal.resetSubmitting();
            }
            throw new Error("Template ID not found in response");
          }
        } else {
          console.error("Failed to create template: unexpected response", response);
          const errorMsg = t("templates.createTemplateError");
          alert(errorMsg);
          if (modal) {
            modal.resetSubmitting();
          }
          throw new Error("Unexpected response format");
        }
      } else {
        // Create empty template
        const category = formData.category as string;
        const response = await apiPost("/templates/empty", {
          name: templateName,
          category: category && category.trim() !== "" ? category.trim() : null
        });

        if (response && response.data) {
          let newTemplate = response.data;
          if (newTemplate && typeof newTemplate === "object" && "template" in newTemplate) {
            newTemplate = newTemplate.template;
          }

          const templateId =
            newTemplate?.id ||
            (newTemplate && typeof newTemplate === "object" && "id" in newTemplate ? newTemplate.id : null);

          if (templateId) {
            // Reset modal submitting state before closing
            if (modal) {
              modal.resetSubmitting();
            }

            // Close modal
            open = false;

            await onCreated(templateId);
          } else {
            console.error("Failed to get template ID from response:", response);
            const errorMsg = t("templates.createTemplateError");
            alert(errorMsg);
            if (modal) {
              modal.resetSubmitting();
            }
            throw new Error("Template ID not found in response");
          }
        } else {
          console.error("Failed to create template: unexpected response", response);
          const errorMsg = t("templates.createTemplateError");
          alert(errorMsg);
          if (modal) {
            modal.resetSubmitting();
          }
          throw new Error("Unexpected response format");
        }
      }
    } catch (error: any) {
      console.error("Failed to create template:", error);
      const errorMessage = error?.message || t("templates.createTemplateError");
      alert(errorMessage);
      // Reset submitting state on error
      if (modal) {
        modal.resetSubmitting();
      }
      // Don't re-throw - let user retry
    }
  };
</script>

<FormModal
  bind:this={modal}
  bind:open
  title={t("templates.createTemplate")}
  submitText={t("templates.create")}
  onSubmit={handleCreateTemplate}
  onCancel={handleCancelCreateTemplate}
>
  {#snippet children(formData)}
    <div class="space-y-4">
      <div>
        <label for="createTemplateName" class="mb-1 block text-sm font-medium text-gray-700">
          {t("templates.templateName")}
        </label>
        <Input
          id="createTemplateName"
          bind:value={
            () => (typeof formData.name === "string" ? formData.name : ""), (value) => (formData.name = value)
          }
          placeholder={t("templates.enterTemplateName")}
          class="w-full"
        />
      </div>
      <div>
        <label for="createTemplateCategory" class="mb-1 block text-sm font-medium text-gray-700">
          {t("templates.category")}
        </label>
        <Select id="createTemplateCategory" bind:value={formData.category} class="w-full">
          <option value="">{t("templates.allCategories")}</option>
          <option value="business">{t("templates.business")}</option>
          <option value="legal">{t("templates.legal")}</option>
          <option value="personal">{t("templates.personal")}</option>
          <option value="education">{t("templates.education")}</option>
        </Select>
      </div>
      <div>
        <span class="mb-1 block text-sm font-medium text-gray-700">
          {t("templates.uploadFromFile")} ({t("templates.optional")})
        </span>
        <label
          for="templateFileInput"
          class="relative block h-32 w-full cursor-pointer rounded-xl border-2 border-dashed border-gray-300 hover:bg-gray-50"
          class:border-blue-400={!!selectedFile}
          class:bg-gray-50={!!selectedFile}
          ondragover={(e) => e.preventDefault()}
          ondrop={handleDrop}
        >
          <div class="absolute top-0 right-0 bottom-0 left-0 flex items-center justify-center">
            <div class="flex flex-col items-center">
              {#if !selectedFile}
                <span class="flex flex-col items-center">
                  <SvgIcon name="cloud-upload" class="h-8 w-8 text-gray-400" />
                  <div class="mt-2 text-sm font-medium text-gray-700">{t("templates.clickToUpload")}</div>
                  <div class="text-xs text-gray-500">{t("templates.dragAndDrop")}</div>
                </span>
              {:else}
                <span class="flex flex-col items-center">
                  <SvgIcon name="document" class="h-8 w-8 text-blue-500" />
                  <div class="mt-2 text-sm font-medium text-gray-700">{selectedFile.name}</div>
                  <button
                    type="button"
                    class="mt-1 text-xs text-red-600 hover:text-red-800"
                    onclick={(e) => {
                      e.stopPropagation();
                      removeSelectedFile();
                    }}
                  >
                    {t("templates.removeFile")}
                  </button>
                </span>
              {/if}
            </div>
          </div>
          <input
            id="templateFileInput"
            bind:this={templateFileInput}
            type="file"
            accept=".pdf"
            class="hidden"
            onchange={handleFileSelect}
          />
        </label>
        <p class="mt-1 text-xs text-gray-500">{t("templates.uploadFromFileHint")}</p>
      </div>
    </div>
  {/snippet}
</FormModal>
