<!-- The rows of a bulk send that are wrong, or that could not be sent, with what is wrong. -->
<script lang="ts">
  import Loaded from "@/components/settings/Loaded.svelte";
  import { t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";
  import { toastError } from "@/ui/toast.svelte";
  import { loadRows, rowProblems, type Batch, type Row } from "./batches";

  let { batch, which, label }: { batch: Batch; which: "invalid" | "failed"; label: string } = $props();

  let rows = $state.raw<Row[]>([]);
  let cursor = $state("");
  let loadingMore = $state(false);

  async function load(): Promise<void> {
    const part = await loadRows(batch.id, which);
    rows = part.items;
    cursor = part.next_cursor;
  }

  async function more(): Promise<void> {
    loadingMore = true;
    try {
      const part = await loadRows(batch.id, which, cursor);
      rows = [...rows, ...part.items];
      cursor = part.next_cursor;
    } catch (error) {
      console.error("Failed to load more rows:", error);
      toastError(error);
    } finally {
      loadingMore = false;
    }
  }
</script>

<Loaded {load}>
  <ul aria-label={label}>
    {#each rows as row (row.row)}
      <li>
        <b>{t("batches.check.row", { n: row.row })}</b>
        <div>
          {#each rowProblems(batch, row) as problem, i (i)}
            <p class="why">{problem.why}</p>
            {#if problem.value}<p class="value">{problem.value}</p>{/if}
          {/each}
        </div>
      </li>
    {/each}
  </ul>
  {#if cursor}
    <Button kind="small" busy={loadingMore} onclick={more}>{t("docs.more")}</Button>
  {/if}
</Loaded>

<style>
  ul {
    margin: 12px 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: flex;
    align-items: baseline;
    gap: 14px;
    padding: 8px 0 8px 12px;
    border-left: 6px solid var(--red);
    border-bottom: 1px solid var(--line);
  }
  b {
    flex: none;
    font: 800 24px/1 var(--font-display);
  }
  li > div {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  p {
    margin: 0;
  }
  .why {
    font-weight: 600;
  }
  .value {
    font-size: 14px;
    color: var(--text-2);
  }
</style>
