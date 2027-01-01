<script lang="ts">
  import { onMount } from "svelte";
  import { fetchEvents, fetchStats, type FeedPage, type Stats } from "@/components/documents/activity";
  import ActivityFeed from "@/components/documents/ActivityFeed.svelte";
  import ActivityNumbers from "@/components/documents/ActivityNumbers.svelte";
  import { useShell } from "@/composables/useShell.svelte";
  import { getLocale, t } from "@/i18n/index.svelte";
  import { loadErrorText } from "@/services/api";
  import Band from "@/ui/Band.svelte";
  import Button from "@/ui/Button.svelte";
  import { toastError } from "@/ui/toast.svelte";

  let stats = $state.raw<Stats | null>(null);
  let feed = $state.raw<FeedPage>({ items: [], next_cursor: "" });
  let failure = $state("");
  let loadingMore = $state(false);

  async function load(): Promise<void> {
    failure = "";
    try {
      const [numbers, page] = await Promise.all([fetchStats(), fetchEvents()]);
      stats = numbers;
      feed = page;
    } catch (error) {
      console.error("Failed to load the activity:", error);
      failure = loadErrorText(error);
    }
  }

  async function loadMore(): Promise<void> {
    if (loadingMore) {
      return;
    }
    loadingMore = true;
    try {
      const page = await fetchEvents(feed.next_cursor);
      feed = { ...page, items: [...feed.items, ...page.items] };
    } catch (error) {
      console.error("Failed to load more events:", error);
      toastError(error);
    } finally {
      loadingMore = false;
    }
  }

  onMount(load);

  // The browser has no name of a city in the language of the user, the name of the zone it has
  const zone = $derived(
    new Intl.DateTimeFormat(getLocale(), { timeZoneName: "long" })
      .formatToParts(new Date())
      .find((part) => part.type === "timeZoneName")?.value
  );

  useShell(() => ({
    tone: stats ? "lilac" : "plain",
    back: { href: "/documents", label: t("shell.documents") }
  }));
</script>

<svelte:head>
  <title>{t("docs.activity")} · Firmisto</title>
</svelte:head>

<div class="ui activity">
  {#if failure}
    <div class="note">
      <p role="alert">{failure}</p>
      <Button kind="small" onclick={load}>{t("docs.retry")}</Button>
    </div>
  {:else if !stats}
    <p class="note">{t("common.loading")}</p>
  {:else}
    <Band tone="lilac" class="numbers">
      <a class="back" href="/documents"><span class="arrow" aria-hidden="true">←</span>{t("docs.allDocuments")}</a>
      <ActivityNumbers {stats} />
    </Band>

    <div class="note">
      {#if feed.items.length}
        <ActivityFeed items={feed.items} />
        <div class="end">
          {#if feed.next_cursor}
            <Button kind="small" busy={loadingMore} onclick={loadMore}>{t("docs.more")}</Button>
          {/if}
          <small>{t("docs.feed.timeZone", { zone })}</small>
        </div>
      {:else}
        <p>{t("docs.feed.empty")}</p>
      {/if}
    </div>
  {/if}
</div>

<style>
  .activity {
    min-height: 100%;
  }
  .activity :global(.numbers) {
    padding-bottom: 22px;
  }
  .back {
    display: inline-block;
    font: 600 21px/44px var(--font-display);
    text-decoration: none;
  }
  .note {
    margin: 0;
    padding: 20px var(--gutter);
  }
  .end {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px 18px;
    margin-top: 20px;
  }
  small {
    font-size: 14px;
    color: var(--text-2);
  }

  /* On a phone the top bar has the way back */
  @media (max-width: 767.98px) {
    .back {
      display: none;
    }
  }
</style>
