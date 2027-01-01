<!-- The bulk sends of the organization, so that a person can come back to one. -->
<script lang="ts">
  import Loaded from "@/components/settings/Loaded.svelte";
  import { d, t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";
  import { toastError } from "@/ui/toast.svelte";
  import { listBatches, progressOf, type BatchItem } from "./batches";

  let items = $state.raw<BatchItem[]>([]);
  let cursor = $state("");
  let loadingMore = $state(false);

  async function load(): Promise<void> {
    const part = await listBatches();
    items = part.items;
    cursor = part.next_cursor;
  }

  async function more(): Promise<void> {
    loadingMore = true;
    try {
      const part = await listBatches(cursor);
      items = [...items, ...part.items];
      cursor = part.next_cursor;
    } catch (error) {
      console.error("Failed to load more bulk sends:", error);
      toastError(error);
    } finally {
      loadingMore = false;
    }
  }

  /** What has happened to the rows, in words */
  function counts(item: BatchItem): string {
    const { sent, total } = progressOf(item.counts, item.state);
    const { invalid, failed } = item.counts;
    return [
      item.state === "draft" ? "" : t("batches.list.sent", { sent, total }),
      invalid ? t("batches.list.invalid", { count: invalid }) : "",
      failed ? t("batches.list.failed", { count: failed }) : "",
      item.data_erased_at ? t("batches.list.erased") : ""
    ]
      .filter(Boolean)
      .join(" · ");
  }
</script>

<Loaded {load}>
  {#if items.length}
    <h2>{t("batches.list.title")}</h2>
    <ul>
      {#each items as item (item.id)}
        <li class={item.state}>
          <a href="/documents/import?batch={item.id}">
            <span class="name">{item.file_name}</span>
            <span class="state">{t(`batches.list.state.${item.state}`)}</span>
            <small>{item.template_name || t("batches.list.noTemplate")} · {d(item.created_at)}</small>
            <small>{counts(item)}</small>
          </a>
        </li>
      {/each}
    </ul>
    {#if cursor}
      <Button kind="small" busy={loadingMore} onclick={more}>{t("docs.more")}</Button>
    {/if}
  {/if}
</Loaded>

<style>
  h2 {
    margin: 32px 0 10px;
    font-size: 34px;
  }
  ul {
    margin: 0 0 12px;
    padding: 0;
    list-style: none;
  }
  li {
    border-left: 6px solid var(--line);
    border-bottom: 1px solid var(--line);
  }
  /* The colour says what the word of the state says */
  .checked {
    border-left-color: var(--yellow);
  }
  .running {
    border-left-color: var(--lilac);
  }
  .done {
    border-left-color: var(--mint);
  }
  a {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    justify-content: space-between;
    gap: 0 12px;
    padding: 10px 0 10px 12px;
    text-decoration: none;
    overflow-wrap: anywhere;
  }
  a:hover {
    background: var(--hover);
  }
  .name {
    min-width: 0;
    font-weight: 600;
  }
  .state {
    font: 600 20px/1.2 var(--font-display);
  }
  small {
    flex-basis: 100%;
    font-size: 13px;
    color: var(--text-2);
  }
</style>
