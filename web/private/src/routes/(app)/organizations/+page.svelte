<!-- The organizations of the user. Everyone has this screen, and at least a personal organization. -->
<script lang="ts">
  import { onMount } from "svelte";
  import { getLocale, t } from "@/i18n/index.svelte";
  import { useCurrentUser } from "@/composables/useCurrentUser.svelte";
  import { useShell } from "@/composables/useShell.svelte";
  import { apiGet, apiPost, apiPut, loadErrorText } from "@/services/api";
  import Choice from "@/ui/Choice.svelte";
  import Field from "@/ui/Field.svelte";
  import { toast, toastError } from "@/ui/toast.svelte";
  import { switchOrganization } from "@/utils/auth";
  import OrganizationForm from "@/components/teams/OrganizationForm.svelte";
  import OrganizationRow from "@/components/teams/OrganizationRow.svelte";
  import type { UserOrganization } from "@/models";

  type Values = { name: string; description: string };

  const currentUser = useCurrentUser();
  let organizations = $state<UserOrganization[]>([]);
  let loading = $state(true);
  let failure = $state("");
  let query = $state("");
  let order = $state<"date" | "name">("date");
  let creating = $state(false);
  /** Id of the organization that is being opened */
  let switching = $state("");

  useShell(() => ({
    action: creating
      ? null
      : { label: t("teams.create"), short: t("teams.createShort"), onclick: () => (creating = true) }
  }));

  // The current one first, the others as the server sends them: the newest first
  const shown = $derived.by(() => {
    const sought = query.trim().toLowerCase();
    const found = organizations.filter(({ name, description }) =>
      `${name}\n${description}`.toLowerCase().includes(sought)
    );
    if (order === "name") {
      found.sort((a, b) => a.name.localeCompare(b.name, getLocale()));
    }
    return found.sort((a, b) => Number(b.current) - Number(a.current));
  });

  async function load(): Promise<void> {
    try {
      organizations = (await apiGet<{ organizations: UserOrganization[] }>("/organizations")).data.organizations;
      failure = "";
    } catch (error) {
      console.error("Failed to load organizations:", error);
      failure = loadErrorText(error);
    } finally {
      loading = false;
    }
  }

  async function create(values: Values): Promise<void> {
    await apiPost("/organizations", values);
    creating = false;
    toast(t("teams.created"));
    await load();
  }

  async function save(id: string, values: Values): Promise<void> {
    await apiPut(`/organizations/${id}`, values);
    // The shell shows the name too
    await Promise.all([load(), currentUser.loadUserData()]);
  }

  /** Switching reloads the page, so that every screen reads the data of the new organization. */
  async function open(id: string): Promise<void> {
    if (switching) {
      return;
    }
    switching = id;
    try {
      if (!(await switchOrganization(id))) {
        toast(t("teams.switchError"), { keep: true });
      }
    } catch (error) {
      console.error("Failed to switch the organization:", error);
      toastError(error);
    } finally {
      switching = "";
    }
  }

  onMount(load);
</script>

<svelte:head>
  <title>{t("teams.title")} - goSign</title>
</svelte:head>

<div class="ui">
  <div class="head">
    <h1>{t("teams.title")}</h1>
    <Field type="search" label={t("teams.search")} bind:value={query} />
    <Choice
      kind="tags"
      label={t("teams.order")}
      options={[
        { value: "date", label: t("teams.byDate") },
        { value: "name", label: t("teams.byName") }
      ]}
      bind:value={order}
    />
  </div>

  {#if creating}
    <OrganizationForm submit={t("teams.create")} onsave={create} oncancel={() => (creating = false)} />
  {/if}

  {#if failure}
    <p class="note" role="alert">{failure}</p>
  {:else if loading}
    <p class="note" role="status">{t("common.loading")}</p>
  {/if}

  <ul>
    {#each shown as organization (organization.id)}
      <OrganizationRow
        {organization}
        busy={switching === organization.id}
        onopen={() => open(organization.id)}
        onsave={(values) => save(organization.id, values)}
      />
    {/each}
  </ul>

  {#if !loading && !failure && !shown.length}
    <p class="note">{t("teams.nothingFound")}</p>
  {/if}
</div>

<style>
  .ui {
    padding-bottom: 90px;
  }
  .head {
    display: flex;
    flex-wrap: wrap;
    align-items: end;
    gap: 12px 20px;
    padding: 16px var(--gutter);
  }
  h1 {
    flex: 1 1 auto;
    font-size: 48px;
  }
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .note {
    padding-inline: var(--gutter);
  }
</style>
