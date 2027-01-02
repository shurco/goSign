<!-- The members and invitations of the current organization. The server gives no other one. -->
<script lang="ts">
  import { onMount } from "svelte";
  import { goto } from "$app/navigation";
  import { page } from "$app/state";
  import { getLocale, t } from "@/i18n/index.svelte";
  import { useCurrentUser } from "@/composables/useCurrentUser.svelte";
  import { useShell } from "@/composables/useShell.svelte";
  import { ApiError, apiGet, apiPost, apiPut, loadErrorText } from "@/services/api";
  import Band from "@/ui/Band.svelte";
  import Choice from "@/ui/Choice.svelte";
  import Field from "@/ui/Field.svelte";
  import InkLine from "@/ui/InkLine.svelte";
  import { toast, toastError } from "@/ui/toast.svelte";
  import InvitationRow from "@/components/teams/InvitationRow.svelte";
  import InviteForm from "@/components/teams/InviteForm.svelte";
  import MemberRow from "@/components/teams/MemberRow.svelte";
  import PeopleList from "@/components/teams/PeopleList.svelte";
  import QuitOrganization from "@/components/teams/QuitOrganization.svelte";
  import RemoveMember from "@/components/teams/RemoveMember.svelte";
  import TransferOwnership from "@/components/teams/TransferOwnership.svelte";
  import { mailbox, memberName } from "@/components/teams/people";
  import { isRemoved, onFailedRemoval, removeLater } from "@/components/teams/removals";
  import { invitableRoles, ROLES } from "@/components/teams/rights";
  import { can } from "@/utils/can";
  import type { Organization, OrganizationInvitation, OrganizationMember } from "@/models";

  type Order = "joined" | "name" | "role";

  const currentUser = useCurrentUser();
  const organizationId = page.params.id as string;

  let organization = $state<Organization | null>(null);
  let members = $state<OrganizationMember[]>([]);
  let invitations = $state<OrganizationInvitation[]>([]);
  let failure = $state("");
  let query = $state("");
  let order = $state<Order>("joined");
  let inviting = $state(false);
  /** The member whose removal, or ownership, is being asked about */
  let removing = $state.raw<OrganizationMember | null>(null);
  let heir = $state.raw<OrganizationMember | null>(null);

  const manages = $derived(can("member.manage"));
  // The personal organization stays with its person
  const personal = $derived(currentUser.organization?.personal ?? false);
  const transfers = $derived(can("org.transfer") && !personal);
  const team = $derived(members.filter((member) => !isRemoved(member.id)));
  const pending = $derived(invitations.filter((invitation) => !isRemoved(invitation.id)));

  useShell(() => ({
    tone: organization ? "lilac" : "plain",
    back: { href: "/organizations", label: t("teams.title") },
    action:
      organization && manages && !inviting
        ? { label: t("teams.invite"), short: t("teams.inviteShort"), onclick: () => (inviting = true) }
        : null
  }));

  /** In the order of the choice: as the server sends them, by name or with the highest role first. */
  function ordered<T extends { role: string }>(list: T[], name: (item: T) => string): T[] {
    if (order === "joined") {
      return list;
    }
    const rank = (item: T) => (ROLES as readonly string[]).indexOf(item.role);
    return [...list].sort((a, b) =>
      order === "name" ? name(a).localeCompare(name(b), getLocale()) : rank(b) - rank(a)
    );
  }

  const shownMembers = $derived.by(() => {
    const sought = query.trim().toLowerCase();
    const found = team.filter((member) =>
      `${memberName(member)}\n${member.email ?? ""}\n${t(`organizationMembers.${member.role}`)}`
        .toLowerCase()
        .includes(sought)
    );
    return ordered(found, memberName);
  });
  const shownInvitations = $derived(ordered(pending, (invitation) => invitation.email));

  // Loops for those in the team, dots for the invited
  const steps = $derived([
    ...team.map((member) => ({ label: member.first_name || memberName(member), state: "done" as const })),
    ...pending.map((invitation) => ({ label: mailbox(invitation.email), state: "waiting" as const }))
  ]);
  const lineText = $derived.by(() => {
    const names = (list: string[]) => new Intl.ListFormat(getLocale()).format(list);
    return [
      t("teams.inTeam", { names: names(team.map(memberName)) }),
      pending.length ? t("teams.invitedNames", { names: names(pending.map((invitation) => invitation.email)) }) : ""
    ]
      .filter(Boolean)
      .join(". ");
  });

  async function loadMembers(): Promise<void> {
    members = (await apiGet<{ members: OrganizationMember[] | null }>("/members")).data.members ?? [];
  }

  async function loadInvitations(): Promise<void> {
    const response = await apiGet<{ invitations: OrganizationInvitation[] | null }>("/members/invitations");
    invitations = response.data.invitations ?? [];
  }

  async function load(): Promise<void> {
    try {
      const [answer] = await Promise.all([
        apiGet<{ organization: Organization }>(`/organizations/${organizationId}`),
        loadMembers(),
        currentUser.loadUserData()
      ]);
      if (manages) {
        await loadInvitations();
      }
      organization = answer.data.organization;
    } catch (error) {
      if (error instanceof ApiError && error.status === 404) {
        goto("/organizations"); // not the current one: the members would be of another organization
        return;
      }
      console.error("Failed to load the organization:", error);
      failure = loadErrorText(error);
    }
  }

  async function changeRole(member: OrganizationMember, newRole: string): Promise<boolean> {
    try {
      await apiPut(`/members/${member.id}`, { role: newRole });
      member.role = newRole;
      return true;
    } catch (error) {
      console.error("Failed to change the role:", error);
      toastError(error);
      // Somebody else may have changed the member
      await loadMembers().catch((reason) => console.error("Failed to load members:", reason));
      return false;
    }
  }

  function remove(member: OrganizationMember): void {
    removeLater(member.id, `/members/${member.id}`, t("teams.removed", { name: memberName(member) }));
  }

  /** After the ownership has gone the reader is an administrator, and the list says so */
  async function reloadRights(): Promise<void> {
    await currentUser.loadUserData();
    await loadMembers().catch((reason) => console.error("Failed to load members:", reason));
  }

  async function resend({ email, role: invitedRole }: OrganizationInvitation): Promise<void> {
    try {
      await apiPost("/members/invitations", { email, role: invitedRole });
      toast(t("teams.resent", { email }));
      await loadInvitations();
    } catch (error) {
      console.error("Failed to send the invitation again:", error);
      toastError(error);
    }
  }

  onMount(() => {
    void load();
    return onFailedRemoval(() => Promise.all([loadMembers(), manages ? loadInvitations() : null]));
  });
</script>

<svelte:head>
  <title>{organization?.name ?? t("teams.title")} · Firmisto</title>
</svelte:head>

<div class="ui">
  {#if failure}
    <p class="note" role="alert">{failure}</p>
  {:else if !organization}
    <p class="note" role="status">{t("common.loading")}</p>
  {:else}
    <Band tone="lilac">
      <div class="top">
        <a class="up" href="/organizations"><span class="arrow" aria-hidden="true">←</span>{t("teams.title")}</a>
        <h1>{organization.name}</h1>
        {#if steps.length}
          <div class="ink"><InkLine {steps} size="band" label={lineText} /></div>
        {/if}
      </div>
    </Band>

    {#if inviting && manages}
      <InviteForm roles={invitableRoles()} onsent={loadInvitations} onclose={() => (inviting = false)} />
    {/if}

    <div class="body">
      <div class="head">
        <h2>{t("teams.members")}</h2>
        <Field type="search" label={t("teams.searchMembers")} bind:value={query} />
        <Choice
          kind="tags"
          label={t("teams.order")}
          options={[
            { value: "joined", label: t("teams.byJoined") },
            { value: "name", label: t("teams.byName") },
            { value: "role", label: t("teams.byRole") }
          ]}
          bind:value={order}
        />
      </div>

      <PeopleList>
        {#each shownMembers as member (member.id)}
          <MemberRow
            {member}
            own={member.user_id === currentUser.userData?.id}
            onrole={(newRole) => changeRole(member, newRole)}
            onremove={() => (removing = member)}
            ontransfer={transfers ? () => (heir = member) : undefined}
          />
        {/each}
      </PeopleList>
      {#if !shownMembers.length}
        <p>{t("teams.noMembers")}</p>
      {/if}

      {#if manages}
        <h2 class="pending">{t("teams.pending")}</h2>
        <PeopleList>
          {#each shownInvitations as invitation (invitation.id)}
            <InvitationRow
              {invitation}
              onresend={() => resend(invitation)}
              onrevoke={() =>
                removeLater(
                  invitation.id,
                  `/members/invitations/${invitation.id}`,
                  t("teams.revoked", { email: invitation.email })
                )}
            />
          {/each}
        </PeopleList>
        {#if !shownInvitations.length}
          <p>{t("teams.noInvitations")}</p>
        {/if}
      {/if}

      <QuitOrganization
        {organizationId}
        name={organization.name}
        leavable={!personal}
        deletable={can("org.delete") && !organization.personal}
      />
    </div>

    <RemoveMember bind:member={removing} onremove={remove} />
    <TransferOwnership bind:member={heir} ondone={reloadRights} />
  {/if}
</div>

<style>
  .ui {
    padding-bottom: 90px;
  }
  .note,
  .body {
    padding-inline: var(--gutter);
  }
  .top {
    padding-block: 8px 14px;
  }
  .up {
    display: inline-block;
    font: 600 21px/34px var(--font-display);
    text-decoration: none;
  }
  h1 {
    font-size: clamp(64px, 9vw, 88px);
  }
  .ink {
    margin: 16px calc(-1 * var(--gutter)) 0;
  }
  .head {
    display: flex;
    flex-wrap: wrap;
    align-items: end;
    gap: 12px 20px;
    padding-block: 16px 8px;
  }
  h2 {
    flex: 1 1 auto;
    font-size: 36px;
  }
  .pending {
    margin: 28px 0 6px;
  }

  /* On a phone the way back is in the top bar */
  @media (max-width: 767.98px) {
    .up {
      display: none;
    }
  }
</style>
