<script lang="ts">
  import type { Snippet } from "svelte";
  import { onMount, tick } from "svelte";
  import { t, getLocale, SUPPORTED_LOCALES } from "@/i18n/index.svelte";
  import { ApiError, apiDelete, apiGet, apiPut, loadErrorText, refusalText } from "@/services/api";
  import ResourceTable from "@/components/common/ResourceTable.svelte";
  import Alert from "@/components/ui/Alert.svelte";
  import FormControl from "@/components/ui/FormControl.svelte";
  import Input from "@/components/ui/Input.svelte";
  import FormModal from "@/components/common/FormModal.svelte";
  import SvgIcon from "@/components/SvgIcon.svelte";

  interface EmailTemplate {
    name: string;
    locale: string;
    subject?: string;
    content: string;
    /** Written by the organization. */
    custom: boolean;
    editable: boolean;
    updated_at?: string;
  }

  /** The emails that can be changed, in all languages. */
  let templates = $state.raw<EmailTemplate[]>([]);
  let loadError = $state("");
  let editingTemplate = $state<EmailTemplate | null>(null);
  let isEditModalOpen = $state(false);
  let formModalRef: ReturnType<typeof FormModal> | undefined = $state();
  let selectedLocale = $state<string>(getLocale());
  const supportedLocales = SUPPORTED_LOCALES;
  const shownTemplates = $derived(templates.filter((template) => template.locale === selectedLocale));

  const templateColumns = $derived.by(() => [
    { key: "name", label: t("settings.templateName"), sortable: true },
    { key: "subject", label: t("settings.subject") },
    {
      key: "updated_at",
      label: t("settings.lastUpdated"),
      formatter: (value: unknown): string => (value ? formatDate(String(value)) : "")
    }
  ]);

  onMount(async () => {
    await loadTemplates();
  });

  async function loadTemplates(): Promise<void> {
    try {
      const { data } = await apiGet<{ templates?: EmailTemplate[] }>("/settings/email/templates");
      templates = (data?.templates ?? []).filter((template) => template.editable);
      loadError = "";
    } catch (error) {
      console.error("Failed to load email templates:", error);
      loadError = loadErrorText(error);
    }
  }

  function getTemplateDisplayName(name: string): string {
    const names: Record<string, string> = {
      base: t("settings.templateBase"),
      invitation: t("settings.templateInvitation"),
      reminder: t("settings.templateReminder"),
      completed: t("settings.templateCompleted"),
      declined: t("settings.templateDeclined"),
      expired: t("settings.templateExpired")
    };
    return names[name] || name;
  }

  function formatDate(dateString: string): string {
    return new Date(dateString).toLocaleDateString();
  }

  function templatePath({ name, locale }: EmailTemplate): string {
    return `/settings/email/templates/${name}?locale=${locale}`;
  }

  async function editTemplate(template: EmailTemplate): Promise<void> {
    editingTemplate = template;
    isEditModalOpen = true;

    // The form starts with the text of the template
    await tick();
    formModalRef?.setFormData({ subject: template.subject ?? "", content: template.content });
  }

  function handleLocaleChange(locale: string): void {
    const template = templates.find((other) => other.name === editingTemplate?.name && other.locale === locale);
    if (template) {
      editTemplate(template);
    }
  }

  function closeEditModal(): void {
    editingTemplate = null;
    isEditModalOpen = false;
  }

  async function saveTemplate(formData: Record<string, unknown>): Promise<void> {
    if (!editingTemplate) {
      return;
    }

    try {
      await apiPut(templatePath(editingTemplate), { subject: formData.subject, content: formData.content });
      await loadTemplates();
      closeEditModal();
    } catch (error) {
      console.error("Failed to save email template:", error);
      const invalid = error instanceof ApiError && error.code === "email_template_invalid";
      alert(
        invalid ? `${t("settings.invalidTemplate")}\n${error.message}` : refusalText(error, t("settings.saveError"))
      );
    }
  }

  async function restoreTemplate(template: EmailTemplate): Promise<void> {
    if (!confirm(t("settings.confirmRestoreTemplate"))) {
      return;
    }

    try {
      await apiDelete(templatePath(template));
      await loadTemplates();
    } catch (error) {
      console.error("Failed to restore email template:", error);
      alert(refusalText(error, t("settings.restoreError")));
    }
  }
</script>

{#snippet nameCell(item: unknown, _value: string)}
  <span class="font-medium">{getTemplateDisplayName((item as EmailTemplate).name)}</span>
{/snippet}

{#snippet subjectCell(_item: unknown, value: string)}
  {#if value}
    <span class="text-gray-700">{value}</span>
  {:else}
    <span class="text-gray-400 italic">{t("common.optional")}</span>
  {/if}
{/snippet}

{#snippet actionsCell(item: unknown)}
  <div class="flex justify-end gap-1">
    {#if (item as EmailTemplate).custom}
      <button
        class="cursor-pointer rounded-full p-1.5 text-gray-400 transition-colors hover:text-red-600"
        title={t("settings.restoreTemplate")}
        onclick={(e) => {
          e.stopPropagation();
          restoreTemplate(item as EmailTemplate);
        }}
      >
        <SvgIcon name="trash-x" class="h-5 w-5 stroke-[2]" />
      </button>
    {/if}
    <button
      class="cursor-pointer rounded-full p-1.5 text-gray-400 transition-colors hover:text-gray-600"
      title={t("common.edit")}
      onclick={(e) => {
        e.stopPropagation();
        editTemplate(item as EmailTemplate);
      }}
    >
      <SvgIcon name="settings" class="h-5 w-5 stroke-[2]" />
    </button>
  </div>
{/snippet}

<div class="space-y-4">
  <!-- Language Filter -->
  <div class="flex items-center gap-4">
    <FormControl label={t("settings.language")}>
      <div class="flex flex-wrap gap-2">
        {#each Object.entries(supportedLocales) as [code, name] (code)}
          <button
            class={[
              "cursor-pointer rounded-md border px-4 py-2 text-sm font-medium transition-colors",
              selectedLocale === code
                ? "border-blue-500 bg-blue-50 text-blue-700"
                : "border-gray-300 bg-white text-gray-700 hover:bg-gray-50"
            ].join(" ")}
            onclick={() => (selectedLocale = code)}
          >
            {name}
          </button>
        {/each}
      </div>
    </FormControl>
  </div>

  {#if loadError}
    <Alert variant="error">{loadError}</Alert>
  {:else}
    <ResourceTable
      data={shownTemplates}
      idKey="name"
      columns={templateColumns}
      hasActions={true}
      showPagination={false}
      searchable={false}
      showFilters={false}
      showEdit={false}
      showDelete={false}
      emptyMessage={t("settings.noEmailTemplates")}
      cellSnippets={{
        name: nameCell as Snippet<[item: unknown, value: string]>,
        subject: subjectCell as Snippet<[item: unknown, value: string]>
      }}
      actions={actionsCell}
    />
  {/if}

  <!-- Edit Modal -->
  {#if editingTemplate}
    <FormModal
      bind:this={formModalRef}
      bind:open={isEditModalOpen}
      title={t("settings.editEmailTemplate")}
      size="xl"
      onClose={closeEditModal}
      onSubmit={saveTemplate}
    >
      {#snippet children(formData)}
        <FormControl label={t("settings.language")}>
          <div class="flex flex-wrap gap-2">
            {#each Object.entries(supportedLocales) as [code, name] (code)}
              <button
                class={[
                  "cursor-pointer rounded-md border px-4 py-2 text-sm font-medium transition-colors",
                  editingTemplate?.locale === code
                    ? "border-blue-500 bg-blue-50 text-blue-700"
                    : "border-gray-300 bg-white text-gray-700 hover:bg-gray-50"
                ].join(" ")}
                onclick={() => handleLocaleChange(code)}
              >
                {name}
              </button>
            {/each}
          </div>
        </FormControl>

        {#if editingTemplate?.name !== "base"}
          <FormControl label={t("settings.subject")}>
            <Input
              value={String(formData.subject || "")}
              placeholder={t("settings.emailSubjectPlaceholder")}
              oninput={(e) => (formData.subject = e.currentTarget.value)}
            />
          </FormControl>
        {/if}

        <FormControl label={t("settings.templateContent")} required>
          <textarea
            value={String(formData.content || "")}
            class="min-h-[400px] w-full rounded-md border border-gray-300 px-3 py-2 font-mono text-sm"
            placeholder={t("settings.emailTemplatePlaceholder")}
            oninput={(e) => (formData.content = e.currentTarget.value)}></textarea>
        </FormControl>

        <div class="rounded-md bg-blue-50 p-3 text-sm text-blue-800">
          <p class="font-medium">{t("settings.availableVariables")}:</p>
          <ul class="mt-1 list-inside list-disc space-y-1">
            <li>{t("settings.variableRecipientName")}</li>
            <li>{t("settings.variableDocumentName")}</li>
            <li>{t("settings.variableSigningLink")}</li>
            <li>{t("settings.variableExpiresAt")}</li>
            <li>{t("settings.variableSenderName")}</li>
            <li>{t("settings.variableCustomMessage")}</li>
            <li>{t("settings.variableSignerName")}</li>
            <li>{t("settings.variableReason")}</li>
          </ul>
        </div>
      {/snippet}
    </FormModal>
  {/if}
</div>
