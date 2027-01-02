<script lang="ts">
  import { onMount } from "svelte";
  import NextStep from "@/components/settings/NextStep.svelte";
  import { sections } from "@/components/settings/sections";
  import SourceLink from "@/components/shell/SourceLink.svelte";
  import { STATUSES, type SectionState } from "@/components/settings/status";
  import { useCurrentUser } from "@/composables/useCurrentUser.svelte";
  import { t } from "@/i18n/index.svelte";
  import { apiGet } from "@/services/api";
  import { loadAll } from "@/services/list";
  import Button from "@/ui/Button.svelte";
  import { logout } from "@/utils/auth";

  const currentUser = useCurrentUser();

  const groups = $derived(currentUser.profile ? sections(currentUser.profile) : []);

  /** Answer of every request by its path: absent while it runs, null after a failure */
  const answers = $state<Record<string, { data: any } | null | undefined>>({});

  async function load(path: string): Promise<void> {
    answers[path] = undefined;
    try {
      const list = Object.values(STATUSES).some((source) => source.path === path && source.list);
      answers[path] = { data: list ? await loadAll(path) : (await apiGet(path)).data };
    } catch (error) {
      console.error(`Failed to load ${path}:`, error);
      answers[path] = null;
    }
  }

  onMount(() => {
    // Sections that share a path share the request
    const paths = groups.flatMap((group) => group.items.map((item) => STATUSES[item.id].path));
    new Set(paths).forEach((path) => path && load(path));
  });

  function statusOf(id: string): SectionState["status"] {
    const { path, read } = STATUSES[id];
    const answer = path ? answers[path] : { data: undefined };
    if (!answer) {
      return answer === null ? "failed" : undefined;
    }
    return read(answer.data, currentUser.profile!);
  }

  const shown = $derived(
    groups.map(({ group, items }) => ({ group, items: items.map((item) => ({ ...item, status: statusOf(item.id) })) }))
  );
</script>

<svelte:head><title>{t("shell.settings")} · Firmisto</title></svelte:head>

<NextStep items={shown.flatMap((group) => group.items)} />

<div class="groups">
  {#each shown as { group, items } (group)}
    <section aria-labelledby="group-{group}">
      <h2 id="group-{group}">{t(`prefs.groups.${group}`)}</h2>
      <ul>
        {#each items as { id, href, status } (id)}
          <li data-section={id}>
            <a {href}>
              <span class="name">{t(`prefs.sections.${id}`)}</span>
              {#if status && status !== "failed"}
                <span class="status"><span class={["mark", status.mark]} aria-hidden="true"></span>{status.text}</span>
              {/if}
            </a>
            {#if status === "failed"}
              <p class="status">
                {t("prefs.loadFailed")}
                <Button kind="link" onclick={() => load(STATUSES[id].path!)}>{t("prefs.retry")}</Button>
              </p>
            {/if}
          </li>
        {/each}
      </ul>
      {#if group === "account"}
        <div class="out">
          <Button kind="small" onclick={logout}>{t("prefs.signOut")}</Button>
        </div>
      {/if}
    </section>
  {/each}
</div>
<footer><SourceLink /></footer>

<style>
  footer {
    padding: 12px var(--gutter) 20px;
    font-size: 14px;
    color: var(--text-2);
  }
  .groups {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
  section {
    min-width: 0;
    padding: 18px var(--gutter) 26px;
    border-right: 1px solid var(--line);
  }
  section:last-child {
    border: 0;
  }
  h2 {
    margin-bottom: 6px;
    font: 600 15px/1.4 var(--font-text);
    letter-spacing: 0;
  }
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    padding-block: 9px 10px;
    border-bottom: 1px solid var(--line);
  }
  a {
    display: block;
    text-decoration: none;
  }
  .name {
    display: block;
    font: 800 35px/0.95 var(--font-display);
    letter-spacing: -0.01em;
    overflow-wrap: anywhere;
  }
  a:hover .name {
    text-decoration: underline 4px;
    text-underline-offset: 5px;
  }
  .status {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 7px;
    margin: 3px 0 0;
    font-size: 14px;
    color: var(--text-2);
    overflow-wrap: anywhere;
  }
  .mark {
    flex: none;
    width: 11px;
    height: 11px;
    box-sizing: border-box;
    border: 1.5px solid var(--ink);
    border-radius: 50%;
  }
  .ok {
    background: var(--mint);
  }
  .warn {
    background: var(--yellow);
  }
  .error {
    background: var(--red);
  }
  .out {
    margin-top: 16px;
  }

  @media (max-width: 767.98px) {
    .groups {
      grid-template-columns: minmax(0, 1fr);
    }
    section {
      border-right: 0;
    }
  }
</style>
