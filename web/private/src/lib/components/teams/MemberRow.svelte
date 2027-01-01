<!-- A member with the loops of those who are in the team, and what the reader may do with them. -->
<script lang="ts">
  import { d, t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";
  import InkLine from "@/ui/InkLine.svelte";
  import { memberName } from "./people";
  import { canChange, grantableRoles } from "./rights";
  import type { OrganizationMember } from "@/models";

  interface Props {
    member: OrganizationMember;
    /** The member is the reader */
    own: boolean;
    /** False if the server has not taken the new role */
    onrole: (role: string) => Promise<boolean>;
    onremove: () => void;
    /** Not set if the reader may not give the ownership away */
    ontransfer?: () => void;
  }

  let { member, own, onrole, onremove, ontransfer }: Props = $props();

  const name = $derived(memberName(member));
  const editable = $derived(canChange(member.role, own));

  async function change(select: HTMLSelectElement): Promise<void> {
    if (!(await onrole(select.value))) {
      select.value = member.role; // the data has not changed, so the page would not do it
    }
  }
</script>

<li class="person">
  <div class="line"><InkLine steps={[{ label: name, state: "done" }]} size="row" label="" /></div>
  <div class="who">
    <b>{name}</b>
    {#if own}<span>{t("teams.you")}</span>{/if}
    {#if member.email && member.email !== name}<small>{member.email}</small>{/if}
  </div>
  {#if editable}
    <select
      aria-label={t("teams.roleOf", { name })}
      value={member.role}
      onchange={(event) => change(event.currentTarget)}
    >
      {#each grantableRoles() as role (role)}
        <option value={role}>{t(`organizationMembers.${role}`)}</option>
      {/each}
    </select>
  {:else}
    <span class="role">{t(`organizationMembers.${member.role}`)}</span>
  {/if}
  <small class="since">{t("teams.since", { date: d(member.joined_at) })}</small>
  <div class="actions">
    {#if ontransfer && !own && member.role !== "owner"}
      <Button kind="small" aria-label={t("access.makeOwnerName", { name })} onclick={ontransfer}>
        {t("access.makeOwner")}
      </Button>
    {/if}
    {#if editable}
      <Button kind="small" aria-label={t("teams.removeName", { name })} onclick={onremove}>{t("teams.remove")}</Button>
    {/if}
  </div>
</li>
