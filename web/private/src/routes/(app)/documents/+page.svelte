<script lang="ts">
  import { onDestroy } from "svelte";
  import { goto } from "$app/navigation";
  import { page } from "$app/state";
  import DocumentHero from "@/components/documents/DocumentHero.svelte";
  import DocumentRow from "@/components/documents/DocumentRow.svelte";
  import EmptyCabinet from "@/components/documents/EmptyCabinet.svelte";
  import { fetchDocuments, type DocumentItem, type DocumentList } from "@/components/documents/documents";
  import { useCurrentUser } from "@/composables/useCurrentUser.svelte";
  import { useShell } from "@/composables/useShell.svelte";
  import { getLocale, t } from "@/i18n/index.svelte";
  import { loadErrorText } from "@/services/api";
  import type { Tone } from "@/ui/Band.svelte";
  import Button from "@/ui/Button.svelte";
  import Choice from "@/ui/Choice.svelte";
  import FindLine from "@/ui/FindLine.svelte";
  import { toastError } from "@/ui/toast.svelte";
  import { can } from "@/utils/can";
  import { myTurn, unopenedDays } from "@/utils/status";

  const GROUPS = ["all", "mine", "others", "draft", "archive"] as const;
  type Group = (typeof GROUPS)[number];
  const STATES = ["sent", "draft", "completed", "declined", "expired", "voided"];
  const SEARCH_DELAY_MS = 300;

  const currentUser = useCurrentUser();

  // The group is in the address, so it stays after a reload and can be sent as a link
  const group = $derived<Group>(GROUPS.find((name) => name === page.url.searchParams.get("group")) ?? "all");
  let search = $state("");
  let query = $state("");
  let order = $state("new");

  let list = $state.raw<DocumentList | null>(null);
  let urgent = $state.raw<DocumentItem | undefined>();
  let unopened = $state.raw<DocumentItem | undefined>();
  let failure = $state("");
  let loadingMore = $state(false);

  // Only the answer to the last question is shown, whatever comes back first
  let turn = 0;

  const filter = (name: Group, q: string) => ({ group: name === "all" ? undefined : name, q });
  const expiry = (doc: DocumentItem) => (doc.expires_at ? Date.parse(doc.expires_at) : Infinity);

  async function load(name: Group, q: string): Promise<void> {
    const own = ++turn;
    const withTop = name === "all" && !q;
    try {
      // ponytail: the top is chosen from the 100 newest of a group, the API has no order by deadline
      const [next, mine, others] = await Promise.all([
        fetchDocuments(filter(name, q)),
        withTop ? fetchDocuments({ group: "mine", limit: 100 }) : null,
        withTop ? fetchDocuments({ group: "others", limit: 100 }) : null
      ]);
      if (own !== turn) {
        return;
      }
      const now = Date.now();
      list = next;
      urgent = mine?.items.toSorted((a, b) => expiry(a) - expiry(b)).find(myTurn);
      unopened = others?.items
        .filter((doc) => unopenedDays(doc, now))
        .toSorted((a, b) => unopenedDays(b, now) - unopenedDays(a, now))[0];
      failure = "";
    } catch (error) {
      if (own === turn) {
        console.error("Failed to load documents:", error);
        list = null;
        failure = loadErrorText(error);
      }
    }
  }

  async function loadMore(): Promise<void> {
    if (!list || loadingMore) {
      return;
    }
    const own = turn;
    loadingMore = true;
    try {
      const next = await fetchDocuments({ ...filter(group, query), cursor: list.next_cursor });
      if (own === turn) {
        list = { ...next, items: [...list.items, ...next.items] };
      }
    } catch (error) {
      console.error("Failed to load more documents:", error);
      toastError(error);
    } finally {
      loadingMore = false;
    }
  }

  $effect(() => {
    void load(group, query);
  });

  const reload = () => load(group, query);

  let timer: ReturnType<typeof setTimeout> | undefined;
  function type(value: string): void {
    search = value;
    clearTimeout(timer);
    timer = setTimeout(() => (query = value.trim()), SEARCH_DELAY_MS);
  }
  onDestroy(() => clearTimeout(timer));

  function choose(name: Group): void {
    const address = name === "all" ? "/documents" : `/documents?group=${name}`;
    void goto(address, { replaceState: true, keepFocus: true, noScroll: true });
  }

  const withTop = $derived(group === "all" && !query);
  const top = $derived(withTop ? [urgent, unopened].filter((doc) => doc !== undefined) : []);

  // ponytail: sorts what is loaded, the API gives only the newest first. Add an order to the API if
  // "Show more" makes this misleading.
  const rows = $derived.by(() => {
    const items = (list?.items ?? []).filter((doc) => !top.some((shown) => shown.id === doc.id));
    switch (order) {
      case "old":
        return items.toReversed();
      case "title":
        return items.toSorted((a, b) => a.title.localeCompare(b.title, getLocale()));
      case "state":
        return items.toSorted((a, b) => STATES.indexOf(a.status) - STATES.indexOf(b.status));
      default:
        return items;
    }
  });

  const counts = $derived.by(() => {
    const { mine = 0, others = 0, draft = 0, archive = 0 } = list?.counts ?? {};
    return { all: mine + others + draft + archive, mine, others, draft, archive };
  });
  // An empty cabinet has no filters and no zeros
  const empty = $derived(list !== null && counts.all === 0);

  const canWrite = $derived(can("document.write"));
  const canImport = $derived(can("batch.write"));

  function tone(): Tone {
    if (empty) {
      return canWrite ? "yellow" : "lilac";
    }
    return top.length ? (myTurn(top[0]) ? "red" : "yellow") : "plain";
  }
  useShell(() => ({ tone: tone() }));
</script>

<svelte:head>
  <title>{t("docs.title")} · Firmisto</title>
</svelte:head>

<div class="ui documents">
  <!-- An empty cabinet has a heading of its own -->
  {#if !empty}
    <!-- The bands say what the page is, the heading is for reading aloud -->
    <h1 class="unseen">{t("docs.title")}</h1>
  {/if}

  {#if failure}
    <div class="note">
      <p role="alert">{failure}</p>
      <Button kind="small" onclick={reload}>{t("docs.retry")}</Button>
    </div>
  {:else if !list}
    <p class="note">{t("common.loading")}</p>
  {:else if empty}
    <!-- Which of the two it is depends on the role, which comes with the profile -->
    {#if currentUser.organization}
      <EmptyCabinet canCreate={canWrite} organization={currentUser.organization.name} />
    {:else}
      <p class="note">{t("common.loading")}</p>
    {/if}
  {:else}
    {#each top as doc (doc.id)}
      <DocumentHero {doc} onchange={reload} />
    {/each}

    <div class="filters">
      <Choice
        kind="tags"
        label={t("docs.groupsLabel")}
        options={GROUPS.map((value) => ({ value, label: `${t(`docs.groups.${value}`)} ${counts[value]}` }))}
        bind:value={() => group, choose}
      />
      <FindLine
        searchLabel={t("docs.search")}
        bind:search={() => search, type}
        orderLabel={t("docs.order")}
        orders={["new", "old", "title", "state"].map((value) => ({ value, label: t(`docs.orders.${value}`) }))}
        bind:order
      />
    </div>

    {#if rows.length}
      <ul>
        {#each rows as doc (doc.id)}
          <DocumentRow {doc} onchange={reload} />
        {/each}
      </ul>
    {:else if !top.length}
      <p class="note">{query ? t("docs.nothingFound") : t("docs.nothingHere")}</p>
    {/if}

    {#if list.next_cursor}
      <div class="note">
        <Button kind="small" busy={loadingMore} onclick={loadMore}>{t("docs.more")}</Button>
      </div>
    {/if}
  {/if}

  {#if !empty || canImport}
    <p class="note links">
      {#if !empty}
        <a href="/documents/activity">{t("docs.activity")}</a>
      {/if}
      {#if canImport}
        <a href="/documents/import">{t("batches.title")}</a>
      {/if}
    </p>
  {/if}
</div>

<style>
  .documents {
    min-height: 100%;
  }
  .filters {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 12px 24px;
    padding: 14px var(--gutter);
  }
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .note {
    margin: 0;
    padding: 20px var(--gutter);
  }
  .note p {
    margin: 0 0 12px;
  }
  .links {
    display: flex;
    flex-wrap: wrap;
    gap: 8px 24px;
  }

  /* Five filters are few: all of them on two rows, not some behind the edge */
  @media (max-width: 767.98px) {
    .filters :global(.tags) {
      flex-wrap: wrap;
    }
  }
</style>
