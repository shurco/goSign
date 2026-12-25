<script lang="ts">
  import type { Snippet } from "svelte";
  import { apiDelete, apiGet, apiPatch, apiPost, loadErrorText, refusalText } from "@/services/api";
  import { onMount, getContext } from "svelte";
  import { t } from "@/i18n/index.svelte";
  import ResourceTable from "@/components/common/ResourceTable.svelte";
  import FormModal from "@/components/common/FormModal.svelte";
  import FieldInput from "@/components/common/FieldInput.svelte";
  import FormControl from "@/components/ui/FormControl.svelte";
  import Button from "@/components/ui/Button.svelte";
  import Badge from "@/components/ui/Badge.svelte";
  import Alert from "@/components/ui/Alert.svelte";
  import SvgIcon from "@/components/SvgIcon.svelte";

  interface APIKey {
    id: string;
    name: string;
    enabled: boolean;
    last_used_at?: string;
    expires_at?: string;
  }

  let apiKeys = $state<APIKey[]>([]);
  let loadError = $state("");
  let showAPIKeyModal = $state(false);
  let newAPIKey = $state("");

  // Get trigger ref from parent and register open function
  const apiKeyModalTrigger = getContext<{ value: (() => void) | null }>("apiKeyModalTrigger");

  const apiKeyColumns = $derived.by(() => [
    { key: "name", label: t("apikeys.name"), sortable: true },
    {
      key: "last_used_at",
      label: t("apikeys.lastUsed"),
      formatter: (value: unknown): string => (value ? new Date(String(value)).toLocaleDateString() : t("apikeys.never"))
    },
    {
      key: "expires_at",
      label: t("apikeys.expires"),
      formatter: (value: unknown): string => (value ? new Date(String(value)).toLocaleDateString() : t("apikeys.never"))
    },
    { key: "enabled", label: t("apikeys.status") }
  ]);

  onMount(async () => {
    await loadAPIKeys();
  });

  function openAPIKeyModal(): void {
    newAPIKey = "";
    showAPIKeyModal = true;
  }

  // Register open function with parent
  if (apiKeyModalTrigger) {
    apiKeyModalTrigger.value = () => {
      openAPIKeyModal();
    };
  }

  async function loadAPIKeys(): Promise<void> {
    try {
      const data = await apiGet("/settings/api");
      apiKeys = Array.isArray(data.data) ? data.data : [];
      loadError = "";
    } catch (error) {
      console.error("Failed to load API keys:", error);
      loadError = loadErrorText(error);
    }
  }

  /** The last second of a day like 2026-12-25 here, in Unix seconds: the list shows this day too. */
  function endOfDay(date: string): number {
    return new Date(`${date}T23:59:59`).getTime() / 1000;
  }

  async function saveAPIKey(formData: Record<string, unknown>): Promise<void> {
    try {
      const data = await apiPost("/settings/api", {
        name: formData.name,
        expires_at: formData.expires_at ? endOfDay(String(formData.expires_at)) : undefined
      });
      newAPIKey = data.data.key;
      await loadAPIKeys();
      setTimeout(() => {
        if (confirm(t("apikeys.savedKeyConfirm"))) {
          showAPIKeyModal = false;
          newAPIKey = "";
        }
      }, 2000);
    } catch (error) {
      console.error("Failed to create API key:", error);
      alert(refusalText(error, t("apikeys.createError")));
    }
  }

  async function deleteAPIKey(apiKey: APIKey): Promise<void> {
    if (!confirm(t("apikeys.deleteConfirm"))) {
      return;
    }

    try {
      await apiDelete(`/settings/api/${apiKey.id}`);
      await loadAPIKeys();
    } catch (error) {
      console.error("Failed to delete API key:", error);
      alert(refusalText(error, t("apikeys.deleteError")));
    }
  }

  async function toggleAPIKey(apiKey: APIKey): Promise<void> {
    const enabled = !apiKey.enabled;
    const action = enabled ? "enable" : "disable";

    try {
      await apiPatch(`/settings/api/${apiKey.id}`, { enabled });
      await loadAPIKeys();
    } catch (error) {
      console.error(`Failed to ${action} API key:`, error);
      alert(refusalText(error, t(`apikeys.${action}Error`)));
    }
  }
</script>

{#snippet enabledCell(_item: unknown, value: string)}
  <Badge variant={value ? "success" : "ghost"}>
    {value ? t("apikeys.active") : t("apikeys.disabled")}
  </Badge>
{/snippet}

{#snippet actionsCell(item: unknown)}
  <div class="flex justify-end gap-2">
    <Button
      size="sm"
      variant={(item as APIKey).enabled ? "warning" : "success"}
      onclick={() => toggleAPIKey(item as APIKey)}
    >
      {(item as APIKey).enabled ? t("apikeys.disable") : t("apikeys.enable")}
    </Button>
    <Button size="sm" variant="error" onclick={() => deleteAPIKey(item as APIKey)}>{t("common.delete")}</Button>
  </div>
{/snippet}

<div class="space-y-4">
  {#if loadError}
    <Alert variant="error">{loadError}</Alert>
  {:else}
    <ResourceTable
      data={apiKeys}
      columns={apiKeyColumns}
      hasActions={true}
      showPagination={false}
      searchable={false}
      showFilters={false}
      showEdit={false}
      emptyMessage={t("apikeys.noApiKeys")}
      cellSnippets={{ enabled: enabledCell as Snippet<[item: unknown, value: string]> }}
      actions={actionsCell}
    />
  {/if}

  <!-- API Key Modal -->
  <FormModal bind:open={showAPIKeyModal} title={t("apikeys.createApiKey")} onSubmit={saveAPIKey}>
    {#snippet children(formData)}
      <div class="space-y-4">
        <FieldInput bind:value={formData.name} type="text" placeholder={t("apikeys.keyNamePlaceholder")} required />

        <FormControl label={t("apikeys.expiresAt")}>
          <FieldInput bind:value={formData.expires_at} type="date" />
        </FormControl>

        {#if newAPIKey}
          <Alert variant="info">
            {#snippet icon()}
              <SvgIcon name="info" class="h-6 w-6 shrink-0" />
            {/snippet}
            <div>
              <p class="font-bold">{t("apikeys.saveThisKey")}</p>
              <p class="text-sm">{newAPIKey}</p>
              <p class="mt-1 text-xs">{t("apikeys.wontBeShownAgain")}</p>
            </div>
          </Alert>
        {/if}
      </div>
    {/snippet}
  </FormModal>
</div>
