<script lang="ts">
  import { onMount } from "svelte";
  import { goto } from "$app/navigation";
  import { t } from "@/i18n/index.svelte";
  import { apiGet } from "@/services/api";
  import { switchOrganization } from "@/utils/auth";
  import type { UserOrganization } from "@/models";
  import CreateOrganizationModal from "@/components/organization/CreateOrganizationModal.svelte";
  import EditOrganizationModal from "@/components/organization/EditOrganizationModal.svelte";
  import Badge from "@/components/ui/Badge.svelte";
  import Button from "@/components/ui/Button.svelte";
  import ResourceTable from "@/components/common/ResourceTable.svelte";
  import SvgIcon from "@/components/SvgIcon.svelte";

  let organizations = $state<UserOrganization[]>([]);
  let loading = $state(true);
  let showCreateModal = $state(false);
  let showEditModal = $state(false);

  // The server gives and changes the details only of this one.
  const currentOrganization = $derived(organizations.find((org) => org.current) ?? null);

  const columns = $derived([
    { key: "name", label: t("organizations.organizationName"), sortable: true },
    { key: "description", label: t("organizations.description"), sortable: false },
    {
      key: "created_at",
      label: t("submissions.created"),
      sortable: true,
      formatter: (value: unknown): string => formatDate(value as string)
    }
  ]);

  const loadOrganizations = async () => {
    try {
      const response = await apiGet<{ organizations: UserOrganization[] }>("/organizations");
      organizations = response.data.organizations;
    } catch (error) {
      console.error("Failed to load organizations:", error);
    } finally {
      loading = false;
    }
  };

  const selectOrganization = async (org: UserOrganization) => {
    if (org.current) {
      return;
    }
    const switched = await switchOrganization(org.id).catch(() => false);
    if (!switched) {
      alert(t("organizations.switchError"));
    }
  };

  const formatDate = (dateString: string | undefined) => {
    if (!dateString) {
      return "";
    }
    return new Date(dateString).toLocaleDateString();
  };

  onMount(loadOrganizations);
</script>

<div class="organizations-page">
  <!-- Header -->
  <div class="page-header">
    <div>
      <h1>{t("organizations.title")}</h1>
      <p class="page-subtitle">{t("organizations.description")}</p>
    </div>
    <div class="page-actions">
      <Button variant="primary" onclick={() => (showCreateModal = true)}>
        <SvgIcon name="plus" class="h-4 w-4" />
        {t("organizations.createOrganization")}
      </Button>
    </div>
  </div>

  <!-- Organizations Table -->
  {#snippet cellName(item: unknown, _value: string)}
    <div class="flex items-center gap-2">
      <button
        class="cursor-pointer text-left font-medium text-gray-900 hover:text-blue-600"
        onclick={() => selectOrganization(item as UserOrganization)}
      >
        {(item as UserOrganization).name}
      </button>
      {#if (item as UserOrganization).current}
        <span class="inline-flex items-center rounded-full bg-blue-100 px-2.5 py-0.5 text-xs font-medium text-blue-800">
          {t("organizations.current")}
        </span>
      {/if}
      {#if (item as UserOrganization).personal}
        <Badge variant="ghost">{t("organizations.personal")}</Badge>
      {/if}
    </div>
  {/snippet}

  {#snippet cellDescription(_item: unknown, value: string)}
    <span class="text-sm text-gray-500">
      {value || t("organizations.noDescription")}
    </span>
  {/snippet}

  {#snippet cellCreatedAt(_item: unknown, value: string)}
    <span class="text-sm text-gray-500">{formatDate(value)}</span>
  {/snippet}

  {#snippet rowActions(item: unknown)}
    {#if (item as UserOrganization).current}
      <div class="flex items-center justify-end gap-2">
        {#if ["owner", "admin"].includes((item as UserOrganization).role)}
          <button
            class="cursor-pointer rounded-full p-1.5 text-gray-400 transition-colors hover:text-gray-600"
            title={t("organizations.editOrganization")}
            onclick={(e) => {
              e.stopPropagation();
              showEditModal = true;
            }}
          >
            <SvgIcon name="settings" class="h-5 w-5 stroke-[2]" />
          </button>
        {/if}
        <button
          class="cursor-pointer rounded-full p-1.5 text-gray-400 transition-colors hover:text-gray-600"
          title={t("organizations.manageMembers")}
          onclick={(e) => {
            e.stopPropagation();
            goto(`/organizations/${(item as UserOrganization).id}/members`);
          }}
        >
          <SvgIcon name="users" class="h-5 w-5 stroke-[2]" />
        </button>
      </div>
    {/if}
  {/snippet}

  <ResourceTable
    data={organizations}
    {columns}
    isLoading={loading}
    searchable
    searchKeys={["name", "description"]}
    searchPlaceholder={t("organizations.searchOrganizations")}
    emptyMessage={t("organizations.noOrganizations")}
    showEdit={false}
    showDelete={false}
    cellSnippets={{ name: cellName, description: cellDescription, created_at: cellCreatedAt }}
    actions={rowActions}
  />

  <!-- Create Organization Modal -->
  <CreateOrganizationModal bind:open={showCreateModal} onCreated={loadOrganizations} />

  <!-- Edit Organization Modal -->
  <EditOrganizationModal bind:open={showEditModal} organization={currentOrganization} onUpdated={loadOrganizations} />
</div>
