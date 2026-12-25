<script lang="ts">
  import { tick } from "svelte";
  import { t } from "@/i18n/index.svelte";
  import FormModal from "@/components/common/FormModal.svelte";
  import Input from "@/components/ui/Input.svelte";
  import Select from "@/components/ui/Select.svelte";
  import { apiPut } from "@/services/api";
  import type { Template } from "@/models";

  interface Props {
    open: boolean;
    template: Template | null;
    onSaved: () => Promise<void>;
  }

  let { open = $bindable(), template, onSaved }: Props = $props();

  let modal: ReturnType<typeof FormModal> | undefined = $state();

  const handleEditTemplate = async (formData: Record<string, unknown>) => {
    if (!template) {
      return;
    }

    const name = formData.name as string;
    if (!name || name.trim() === "") {
      return;
    }

    try {
      const category = formData.category as string;
      const updateData: any = {
        name: name.trim()
      };

      // Only include category if it's not empty
      if (category && category.trim() !== "") {
        updateData.category = category.trim();
      } else {
        updateData.category = null;
      }

      const response = await apiPut(`/templates/${template.id}`, updateData);
      if (response && response.data) {
        open = false;
        await onSaved();
      } else {
        alert(t("templates.updateError") || "Failed to update template");
      }
    } catch (error) {
      console.error("Failed to update template:", error);
      alert(t("templates.updateError") || "Failed to update template");
    }
  };

  $effect(() => {
    const edited = template;
    const modalRef = modal;
    if (open && edited && modalRef) {
      void tick().then(() => {
        if (modalRef.setFormData) {
          modalRef.setFormData({
            name: edited.name,
            category: edited.category || ""
          });
        }
      });
    }
  });
</script>

<FormModal
  bind:this={modal}
  bind:open
  title={t("templates.editTemplate")}
  submitText={t("common.save")}
  onSubmitEvent={handleEditTemplate}
>
  {#snippet children(formData)}
    <div class="space-y-4">
      <div>
        <label for="editTemplateName" class="mb-1 block text-sm font-medium text-gray-700">
          {t("templates.templateName")}
        </label>
        <Input
          id="editTemplateName"
          value={(formData.name as string) || ""}
          placeholder={t("templates.enterTemplateName")}
          class="w-full"
          oninput={(e) => {
            formData.name = String(e.currentTarget.value);
          }}
        />
      </div>
      <div>
        <label for="editTemplateCategory" class="mb-1 block text-sm font-medium text-gray-700">
          {t("templates.category")}
        </label>
        <Select id="editTemplateCategory" bind:value={formData.category} class="w-full">
          <option value="">{t("templates.allCategories")}</option>
          <option value="business">{t("templates.business")}</option>
          <option value="legal">{t("templates.legal")}</option>
          <option value="personal">{t("templates.personal")}</option>
          <option value="education">{t("templates.education")}</option>
        </Select>
      </div>
    </div>
  {/snippet}
</FormModal>
