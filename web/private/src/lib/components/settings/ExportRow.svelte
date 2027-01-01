<!-- One export in the list: its filter, what has become of it and what can be done with it. -->
<script lang="ts">
  import { d, t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";
  import InkLine from "@/ui/InkLine.svelte";
  import type { InkStep } from "@/ui/ink";
  import { sizeText } from "@/utils/file";
  import { isBuilding, titleOf, type Export } from "./exports";

  interface Props {
    item: Export;
    ondownload: () => Promise<void>;
    onrebuild: () => Promise<void>;
    ondelete: () => void;
  }

  let { item, ondownload, onrebuild, ondelete }: Props = $props();

  const SEGMENTS = 10;
  const REASONS = ["storage", "file_damaged"];

  /** The button whose action runs */
  let running = $state("");

  const line = $derived.by<InkStep[]>(() => {
    const drawn = item.total ? Math.floor((SEGMENTS * item.done) / item.total) : 0;
    return Array.from({ length: SEGMENTS }, (_, i) => ({ label: String(i), state: i < drawn ? "open" : "waiting" }));
  });

  const text = $derived.by(() => {
    const date = item.expires_at ? d(item.expires_at) : "";
    switch (item.state) {
      case "ready":
        return t("exports.ready", {
          documents: t("exports.documents", { count: item.total }),
          size: sizeText(item.size),
          date
        });
      case "expired":
        return t("exports.expired", { date });
      case "failed": {
        const reason = REASONS.includes(item.error) ? item.error : "failed";
        return t(`exports.failed.${reason}`);
      }
      default:
        return item.total ? t("exports.collected", { done: item.done, total: item.total }) : t("exports.waiting");
    }
  });

  async function run(name: string, action: () => Promise<void>): Promise<void> {
    running = name;
    try {
      await action();
    } finally {
      running = "";
    }
  }
</script>

<li class={item.state}>
  <div class="grow">
    <p class="title">{titleOf(item)}</p>
    <p class="state">{text}</p>
    {#if isBuilding(item)}
      <p class="state">{t("exports.email")}</p>
      <InkLine steps={line} size="row" label="" />
    {/if}
  </div>
  {#if !isBuilding(item)}
    {#if item.state === "ready"}
      <Button busy={running === "download"} onclick={() => run("download", ondownload)}>
        {t("exports.download")}
      </Button>
    {:else}
      <Button kind="small" busy={running === "rebuild"} onclick={() => run("rebuild", onrebuild)}>
        {t("exports.rebuild")}
      </Button>
    {/if}
    <Button kind="small" aria-label="{t('common.delete')}: {titleOf(item)}" onclick={ondelete}>
      {t("common.delete")}
    </Button>
  {/if}
</li>

<style>
  li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 12px;
    padding: 11px 0 11px 10px;
    border-bottom: 1px solid var(--line);
    border-left: 10px solid var(--lilac);
  }
  .ready {
    border-left-color: var(--mint);
  }
  .expired {
    border-left-color: var(--yellow);
  }
  .failed {
    border-left-color: var(--red);
  }
  .grow {
    flex: 1 1 220px;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  p {
    margin: 0;
  }
  .title {
    font-weight: 600;
  }
  .state {
    font-size: 14px;
    color: var(--text-2);
    font-variant-numeric: tabular-nums;
  }
  .failed .state {
    font-weight: 600;
    color: var(--error);
  }
</style>
