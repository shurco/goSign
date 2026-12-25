<script lang="ts">
  import { onMount } from "svelte";
  import { page } from "$app/state";
  import { t } from "@/i18n/index.svelte";
  import { apiDelete, apiGet, apiPut } from "@/services/api";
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
  let currentUserRole = $state("");
  let currentUserId = $state("");

  const orgId = $derived(page.params.organization_id as string);

  const memberColumns = $derived([
    { key: "user_id", label: t("organizationMembers.member"), sortable: true },
    { key: "role", label: t("organizationMembers.role"), sortable: true },
    {
      key: "joined_at",
      label: t("organizationMembers.joined"),
      sortable: true,
      formatter: (value: unknown): string => (value ? formatDate(value as string) : "")
    }
  ]);

  const loadMembers = async () => {
    try {
      const response = await apiGet(`/company/${orgId}/members`);
      members = response.data.members || [];

      // Get current user's role and ID from members list
      // Find current user by matching with stored user data or token
      const storedOrg = localStorage.getItem("current_organization");
      if (storedOrg) {
        try {
          const orgData = JSON.parse(storedOrg);
          currentUserRole = orgData.role || "";
        } catch (e) {
          console.error("Failed to parse current organization:", e);
        }
      }

      // Get current user ID from API
      try {
        const userResponse = await apiGet("/users/me");

        if (userResponse?.data) {
          const currentMember = members.find((m) => m.user_id === userResponse.data.id);

          if (currentMember) {
            currentUserId = currentMember.user_id;
            if (!currentUserRole) {
              currentUserRole = currentMember.role;
            }
          } else {
            // Fallback: if role is set from localStorage, use it
            if (!currentUserRole && storedOrg) {
              try {
                const orgData = JSON.parse(storedOrg);
                currentUserRole = orgData.role || "owner"; // Default to owner if not found
              } catch (e) {
                console.error("Failed to parse stored organization:", e);
              }
            }
          }
        }
      } catch (error) {
        console.error("Failed to load current user:", error);
        // Fallback: use role from localStorage
        if (!currentUserRole && storedOrg) {
          try {
            const orgData = JSON.parse(storedOrg);
            currentUserRole = orgData.role || "owner";
          } catch (e) {
            console.error("Failed to parse stored organization:", e);
          }
        }
      }
    } catch (error) {
      console.error("Failed to load members:", error);
    }
  };

  const loadOrganization = async () => {
    try {
      const response = await apiGet(`/company/${orgId}`);
      organization = response.data.organization;
    } catch (error) {
      console.error("Failed to load organization:", error);
    }
  };

  const canChangeRole = (member: OrganizationMember) => {
    // Can't change owner's role
    if (member.role === "owner") {
      return false;
    }

    // Can't change your own role
    if (member.user_id === currentUserId) {
      return false;
    }

    // Only owners and admins can change roles
    if (currentUserRole === "owner") {
      return true;
    }

    // Admins can change roles but not to admin
    return currentUserRole === "admin" && member.role !== "admin";
  };

  const canRemoveMember = (member: OrganizationMember) => {
    // Can't remove owner
    if (member.role === "owner") {
      return false;
    }

    // Can't remove yourself
    if (member.user_id === currentUserId) {
      return false;
    }

    // Owners can remove anyone except other owners
    if (currentUserRole === "owner") {
      return true;
    }

    // Admins can remove members and viewers
    return currentUserRole === "admin" && (member.role === "member" || member.role === "viewer");
  };

  const changeMemberRole = async (member: OrganizationMember, newRole: string) => {
    try {
      await apiPut(`/company/${orgId}/members/${member.id}/role`, {
        role: newRole
      });

      member.role = newRole as any; // TODO: Fix type casting
    } catch (error) {
      console.error("Failed to change member role:", error);
      // Revert on error - reload members
      await loadMembers();
    }
  };

  const removeMember = async (member: OrganizationMember) => {
    if (!confirm(t("organizationMembers.removeMemberConfirm"))) {
      return;
    }

    try {
      await apiDelete(`/company/${orgId}/members/${member.id}`);
      members = members.filter((m) => m.id !== member.id);
    } catch (error) {
      console.error("Failed to remove member:", error);
      alert(t("organizationMembers.removeMemberError"));
    }
  };

  const formatDate = (dateString: string | undefined) => {
    if (!dateString) {
      return "";
    }
    return new Date(dateString).toLocaleDateString();
  };

  const getRoleLabel = (role: string) => {
    switch (role) {
      case "owner":
        return t("organizationMembers.owner");
      case "admin":
        return t("organizationMembers.admin");
      case "member":
        return t("organizationMembers.member");
      case "viewer":
        return t("organizationMembers.viewer");
      default:
        return role;
    }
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
    await Promise.all([loadOrganization(), loadMembers()]);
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
      <Button variant="primary" onclick={() => (showInviteModal = true)}>
        <SvgIcon name="user-plus" class="h-4 w-4" />
        {t("organizationMembers.inviteMember")}
      </Button>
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
      {getRoleLabel((item as OrganizationMember).role)}
    </Badge>
  {/snippet}

  {#snippet cellJoinedAt(_item: unknown, value: string)}
    <span class="text-sm text-gray-500">{formatDate(value)}</span>
  {/snippet}

  {#snippet memberActions(item: unknown)}
    <div class="flex items-center justify-end gap-2">
      <!-- Role selector -->
      {#if canChangeRole(item as OrganizationMember)}
        <div class="w-32">
          <Select
            value={(item as OrganizationMember).role}
            onchange={(e) => changeMemberRole(item as OrganizationMember, String(e.currentTarget.value))}
          >
            <option value="viewer">{t("organizationMembers.viewer")}</option>
            <option value="member">{t("organizationMembers.member")}</option>
            {#if currentUserRole === "owner"}
              <option value="admin">{t("organizationMembers.admin")}</option>
            {/if}
          </Select>
        </div>
      {/if}

      <!-- Remove member button -->
      {#if canRemoveMember(item as OrganizationMember)}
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

  <Invitations {orgId} {currentUserRole} bind:showInviteModal />
</div>

<style>
  .organization-members-page {
    min-height: 100%;
  }
</style>
