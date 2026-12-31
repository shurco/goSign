<!-- What has happened to the documents, the newest first, under the days it happened. -->
<script lang="ts">
  import { getLocale, t, te } from "@/i18n/index.svelte";
  import { formatDayHeading } from "@/utils/time";
  import type { FeedItem } from "./activity";

  let { items }: { items: FeedItem[] } = $props();

  const TONES: Record<string, string> = {
    submission_sent: "lilac",
    submitter_opened: "lilac",
    submitter_completed: "mint",
    submission_completed: "mint",
    submitter_declined: "ink"
  };

  const days = $derived.by(() => {
    const found: { title: string; items: FeedItem[] }[] = [];
    for (const item of items) {
      const title = formatDayHeading(item.created_at);
      if (found.at(-1)?.title !== title) {
        found.push({ title, items: [] });
      }
      found.at(-1)!.items.push(item);
    }
    return found;
  });

  const time = $derived(new Intl.DateTimeFormat(getLocale(), { hour: "numeric", minute: "2-digit" }));

  function what(item: FeedItem): string {
    const key = `docs.feed.type.${item.type}`;
    return te(key) ? t(key, { name: item.signer_name?.trim() || t("docs.feed.signer") }) : item.message;
  }

  const where = (item: FeedItem): string => [item.location, item.ip && `IP ${item.ip}`].filter(Boolean).join(", ");

  const documentId = (item: FeedItem): string => item.id.split(":")[0];
</script>

{#each days as day (day.title)}
  <h2>{day.title}</h2>
  <ul>
    {#each day.items as item (item.id)}
      <li>
        <span class="mark" data-tone={TONES[item.type] ?? "plain"}></span>
        <time datetime={item.created_at}>{time.format(new Date(item.created_at))}</time>
        <b>{what(item)}</b>
        <span class="doc">
          <!-- A document that was only created can be a draft, the old status page does not know those -->
          {#if item.type === "submission_created"}
            {item.document_name}
          {:else}
            <a href="/submissions/{encodeURIComponent(documentId(item))}/status">{item.document_name}</a>
          {/if}
        </span>
        <span class="where">
          {where(item)}
          {#if item.reason}
            <strong>{t("docs.feed.reason", { reason: item.reason })}</strong>
          {/if}
        </span>
      </li>
    {/each}
  </ul>
{/each}

<style>
  h2 {
    margin: 20px 0 8px;
    font-size: 32px;
  }
  h2:first-child {
    margin-top: 0;
  }
  h2::first-letter {
    text-transform: uppercase;
  }
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: grid;
    grid-template-columns: 10px 72px minmax(0, 1.3fr) minmax(0, 1fr) minmax(0, 1.2fr);
    grid-template-areas: "mark time what doc where";
    gap: 2px 16px;
    align-items: center;
    min-height: 54px;
    border-top: 1px solid var(--line);
    overflow-wrap: anywhere;
  }
  .mark {
    grid-area: mark;
    align-self: stretch;
    background: var(--band);
  }
  .mark[data-tone="plain"] {
    box-shadow: inset 0 0 0 2px var(--ink);
  }
  time {
    grid-area: time;
  }
  b {
    grid-area: what;
    font: 800 27px/1 var(--font-display);
  }
  .doc {
    grid-area: doc;
    font-weight: 600;
  }
  a {
    display: inline-block;
    min-width: 44px;
    padding-block: 11px;
    text-underline-offset: 3px;
  }
  .where {
    grid-area: where;
    font-size: 14px;
    color: var(--text-2);
  }
  .where strong {
    display: block;
    font-weight: 600;
    color: var(--text);
  }

  @media (max-width: 959.98px) {
    li {
      grid-template-columns: 10px minmax(0, 1fr) auto;
      grid-template-areas:
        "mark doc time"
        "mark what what"
        "mark where where";
      align-items: start;
      padding-block: 9px;
    }
    time {
      padding-top: 11px;
    }
    .doc {
      font: 800 29px/1 var(--font-display);
    }
    b {
      font: 400 15px/1.3 var(--font-text);
    }
  }
</style>
