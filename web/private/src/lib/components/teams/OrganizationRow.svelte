<!-- One organization of the list. The current one is large, and only it can be changed. -->
<script lang="ts">
  import { d, t } from "@/i18n/index.svelte";
  import Band from "@/ui/Band.svelte";
  import Button from "@/ui/Button.svelte";
  import OrganizationForm from "./OrganizationForm.svelte";
  import { isManager } from "./rights";
  import type { UserOrganization } from "@/models";

  interface Props {
    organization: UserOrganization;
    /** The switch to this one is running */
    busy: boolean;
    onopen: () => void;
    onsave: (values: { name: string; description: string }) => Promise<void>;
  }

  let { organization, busy, onopen, onsave }: Props = $props();

  let editing = $state(false);

  const membersPage = $derived(`/organizations/${organization.id}`);
</script>

<li class={{ current: organization.current }}>
  {#if editing}
    <OrganizationForm
      {organization}
      submit={t("common.save")}
      onsave={async (values) => {
        await onsave(values);
        editing = false;
      }}
      oncancel={() => (editing = false)}
    />
  {:else}
    <Band tone={organization.current ? "lilac" : "plain"}>
      <div class="content">
        <div class="about">
          <h2>
            {#if organization.current}
              <a href={membersPage}>{organization.name}</a>
            {:else}
              {organization.name}
            {/if}
          </h2>
          <p class="tags">
            {#if organization.current}<strong>{t("teams.current")}</strong>{/if}
            {#if organization.personal}<strong>{t("teams.personal")}</strong>{/if}
          </p>
          <p>{organization.description || t("teams.noDescription")}</p>
          <p class="meta">
            <span>{t("teams.youAre", { role: t(`organizationMembers.${organization.role}`) })}</span>
            <span>{t("teams.people", { count: organization.members_count })}</span>
            <span>{t("teams.createdOn", { date: d(organization.created_at) })}</span>
          </p>
        </div>
        <div class="actions">
          {#if organization.current}
            <Button kind="small" href={membersPage}>{t("teams.members")}</Button>
            {#if isManager(organization.role)}
              <Button kind="small" onclick={() => (editing = true)}>{t("common.edit")}</Button>
            {/if}
          {:else}
            <Button {busy} onclick={onopen}>{t("teams.open")}</Button>
          {/if}
        </div>
      </div>
    </Band>
  {/if}
</li>

<style>
  li:not(.current) {
    border-top: 1px solid var(--line);
  }
  .content {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 12px 20px;
    padding-block: 16px;
  }
  .about {
    flex: 1 1 260px;
    min-width: 0;
  }
  h2 {
    font-size: 48px;
  }
  .current h2 {
    font-size: clamp(64px, 9vw, 92px);
  }
  h2 a {
    text-decoration: none;
  }
  h2 a:hover {
    text-decoration: underline;
    text-decoration-thickness: 4px;
  }
  p {
    margin: 6px 0 0;
    overflow-wrap: anywhere;
  }
  .tags,
  .meta {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 14px;
  }
  .tags:empty {
    display: none;
  }
  .tags strong {
    font: 600 21px/1.05 var(--font-display);
  }
  .meta {
    font-size: 14px;
    color: var(--text-2);
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 12px 8px;
  }
</style>
