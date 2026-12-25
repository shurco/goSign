<script lang="ts">
  import { onMount } from "svelte";
  import { goto } from "$app/navigation";
  import { page } from "$app/state";
  import { t } from "@/i18n/index.svelte";
  import { ApiError, apiDelete, apiGet, apiPut } from "@/services/api";
  import { useCurrentUser } from "@/composables/useCurrentUser.svelte";
  import { formatDate } from "@/utils/time";
  import type { Organization, OrganizationMember } from "@/models";
  import ResourceTable from "@/components/common/ResourceTable.svelte";
  import Invitations from "@/components/organization/Invitations.svelte";
  import Button from "@/components/ui/Button.svelte";
  import Select from "@/components/ui/Select.svelte";
  import Badge from "@/components/ui/Badge.svelte";
  import SvgIcon from "@/components/SvgIcon.svelte";

  let organization = $state<Organization | null>(null);
  let members = $state<OrganizationMember[]>([]);
  let loading = $state(true);
  let showInviteModal = $state(false);

  const currentUser = useCurrentUser();
  const orgId = $derived(page.params.organization_id as string);

  const memberColumns = $derived([
    { key: "user_id", label: t("organizationMembers.member"), sortable: true },
    { key: "role", label: t("organizationMembers.role"), sortable: true },
    {
      key: "joined_at",
      label: t("organizationMembers.joined"),
      sortable: true,
      formatter: (value: unknown): string => formatDate(value as string)
    }
  ]);

  const currentUserRole = $derived(currentUser.organization?.role ?? "");
  const canManage = $derived(currentUserRole === "owner" || currentUserRole === "admin");
  const ownMember = $derived(members.find((m) => m.user_id === currentUser.userData?.id));

  const loadMembers = async () => {
    try {
      const response = await apiGet("/members");
      members = response.data.members || [];
    } catch (error) {
      console.error("Failed to load members:", error);
    }
  };

  const loadOrganization = async () => {
    try {
      const response = await apiGet(`/organizations/${orgId}`);
      organization = response.data.organization;
    } catch (error) {
      if (error instanceof ApiError && error.status === 404) {
        goto("/organizations"); // not the current one: the members below would be of another organization
        return;
      }
      console.error("Failed to load organization:", error);
    }
  };

  const canChange = (member: OrganizationMember) => {
    if (member === ownMember) {
      return false;
    }
    return currentUserRole === "owner" || (canManage && (member.role === "member" || member.role === "viewer"));
  };

  const changeMemberRole = async (member: OrganizationMember, select: HTMLSelectElement) => {
    const role = select.value as OrganizationMember["role"];
    try {
      await apiPut(`/members/${member.id}`, { role });

      member.role = role;
    } catch (error) {
      console.error("Failed to change member role:", error);
      select.value = member.role; // the data has not changed, so the page would not do it
      alert(t("organizationMembers.changeRoleError"));
      // Somebody else may have changed the member
      await loadMembers();
    }
  };

  const removeMember = async (member: OrganizationMember) => {
    if (!confirm(t("organizationMembers.removeMemberConfirm"))) {
      return;
    }

    try {
      await apiDelete(`/members/${member.id}`);
      members = members.filter((m) => m.id !== member.id);
    } catch (error) {
      console.error("Failed to remove member:", error);
      alert(t("organizationMembers.removeMemberError"));
    }
  };

  /**
   * Leave or delete the organization. After it the token works nowhere, so the next request, on
   * the page with the list, gets one for the personal organization and reloads the page.
   */
  const quitOrganization = async (question: string, path: string, failure: string) => {
    if (!confirm(t(question, { name: organization?.name }))) {
      return;
    }

    try {
      await apiDelete(path);
    } catch (error) {
      console.error("Failed to quit the organization:", error);
      alert(t(error instanceof ApiError && error.code === "last_owner" ? "organizations.lastOwner" : failure));
      return;
    }
    goto("/organizations");
  };

  const getRoleBadgeVariant = (role: string): "success" | "primary" | "ghost" | "warning" => {
    switch (role) {
      case "owner":
        return "success";
      case "admin":
        return "primary";
      case "member":
        return "ghost";
      default:
        return "warning";
    }
  };

  onMount(async () => {
    await Promise.all([loadOrganization(), loadMembers(), currentUser.loadUserData()]);
    loading = false;
  });
</script>

<div class="organization-members-page">
  <!-- Header -->
  <div class="page-header">
    <div>
      <h1>
        {organization?.name || t("organizations.title")} - {t("organizationMembers.title")}
      </h1>
      <p class="page-subtitle">{t("organizationMembers.description")}</p>
    </div>
    <div class="page-actions">
      {#if ownMember && !currentUser.organization?.personal}
        <Button
          variant="ghost"
          onclick={() =>
            quitOrganization("organizations.exitConfirm", `/members/${ownMember.id}`, "organizations.exitError")}
        >
          {t("organizations.exitOrganization")}
        </Button>
      {/if}
      {#if organization && !organization.personal && currentUserRole === "owner"}
        <Button
          variant="error"
          onclick={() =>
            quitOrganization("organizations.deleteConfirm", `/organizations/${orgId}`, "organizations.deleteError")}
        >
          {t("organizations.deleteOrganization")}
        </Button>
      {/if}
      {#if canManage}
        <Button variant="primary" onclick={() => (showInviteModal = true)}>
          <SvgIcon name="user-plus" class="h-4 w-4" />
          {t("organizationMembers.inviteMember")}
        </Button>
      {/if}
    </div>
  </div>

  <!-- Members Table -->
  {#snippet cellUserId(item: unknown, _value: string)}
    <div class="flex items-center gap-2">
      <div class="flex h-8 w-8 items-center justify-center rounded-full bg-gray-300">
        <SvgIcon name="user" class="h-4 w-4 text-gray-600" />
      </div>
      <div class="flex flex-col">
        <span class="font-medium text-gray-900">
          {(item as OrganizationMember).email ||
            (item as OrganizationMember).user_name ||
            (item as OrganizationMember).user_id}
        </span>
        {#if (item as OrganizationMember).first_name || (item as OrganizationMember).last_name}
          <span class="text-xs text-gray-500">
            {(item as OrganizationMember).first_name}
            {(item as OrganizationMember).last_name}
          </span>
        {/if}
      </div>
    </div>
  {/snippet}

  {#snippet cellRole(item: unknown, _value: string)}
    <Badge variant={getRoleBadgeVariant((item as OrganizationMember).role)}>
      {t(`organizationMembers.${(item as OrganizationMember).role}`)}
    </Badge>
  {/snippet}

  {#snippet cellJoinedAt(_item: unknown, value: string)}
    <span class="text-sm text-gray-500">{formatDate(value)}</span>
  {/snippet}

  {#snippet memberActions(item: unknown)}
    <div class="flex items-center justify-end gap-2">
      <!-- Role selector -->
      {#if canChange(item as OrganizationMember)}
        <div class="w-32">
          <Select
            value={(item as OrganizationMember).role}
            onchange={(e) => changeMemberRole(item as OrganizationMember, e.currentTarget)}
          >
            <option value="viewer">{t("organizationMembers.viewer")}</option>
            <option value="member">{t("organizationMembers.member")}</option>
            {#if currentUserRole === "owner"}
              <option value="admin">{t("organizationMembers.admin")}</option>
              <option value="owner">{t("organizationMembers.owner")}</option>
            {/if}
          </Select>
        </div>
      {/if}

      <!-- Remove member button -->
      {#if canChange(item as OrganizationMember)}
        <button
          class="cursor-pointer rounded-full p-1.5 text-gray-400 transition-colors hover:text-red-600"
          title={t("organizationMembers.removeMember")}
          onclick={(e) => {
            e.stopPropagation();
            removeMember(item as OrganizationMember);
          }}
        >
          <SvgIcon name="trash-x" class="h-5 w-5 stroke-[2]" />
        </button>
      {/if}
    </div>
  {/snippet}

  <ResourceTable
    data={members}
    columns={memberColumns}
    isLoading={loading}
    searchable={true}
    searchKeys={["user_id", "role"]}
    searchPlaceholder={t("organizationMembers.searchMembers")}
    emptyMessage={t("organizationMembers.noMembers")}
    hasActions={true}
    showEdit={false}
    showDelete={false}
    cellSnippets={{ user_id: cellUserId, role: cellRole, joined_at: cellJoinedAt }}
    actions={memberActions}
  />

  {#if canManage}
    <Invitations {currentUserRole} bind:showInviteModal />
  {/if}
</div>

<style>
  .organization-members-page {
    min-height: 100%;
  }
</style>
