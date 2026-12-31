<!-- On a wide screen the document stands left of the question and goes to its place by itself. -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import DocumentView from "./DocumentView.svelte";
  import DraftLink from "./DraftLink.svelte";
  import type { PortalState } from "./state.svelte";

  let { portal }: { portal: PortalState } = $props();

  let pane = $state<HTMLElement>();

  const current = $derived(portal.step?.kind === "question" ? portal.step.key : undefined);
  const pages = $derived(portal.data?.pages ?? []);
  const shown = $derived.by(() => {
    const place = portal.data?.form?.fields.find((field) => field.id === current)?.places[0];
    return Math.max(
      0,
      pages.findIndex((page) => page.id === place?.page_id)
    );
  });

  $effect(() => {
    if (current) {
      pane?.querySelector(".current")?.scrollIntoView?.({ block: "center" });
    }
  });
</script>

<aside class="pane ui" aria-label={t("portal.document.region")} bind:this={pane}>
  <header>
    <h2>{portal.data!.title}</h2>
    <span>{t("portal.document.page", { n: shown + 1, total: pages.length })}</span>
    <DraftLink {portal} />
  </header>
  <DocumentView {portal} {current} />
</aside>

<style>
  .pane {
    display: none;
  }
  @media (min-width: 900px) {
    .pane {
      position: sticky;
      top: 0;
      display: block;
      height: 100dvh;
      overflow-y: auto;
      padding: 0 32px 32px;
      background: var(--hover);
    }
  }
  header {
    position: sticky;
    top: 0;
    z-index: 1;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 16px;
    margin-inline: -32px;
    padding: 12px 32px;
    font-size: 16px;
    background: var(--paper);
  }
  h2 {
    font-size: 28px;
  }
  header > :global(:last-child) {
    margin-left: auto;
  }
</style>
