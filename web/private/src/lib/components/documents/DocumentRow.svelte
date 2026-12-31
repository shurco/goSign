<script lang="ts">
  import { t, te } from "@/i18n/index.svelte";
  import InkLine from "@/ui/InkLine.svelte";
  import Swipe from "@/ui/Swipe.svelte";
  import { documentTone, myTurn, unopenedDays } from "@/utils/status";
  import { formatDay, formatMoment } from "@/utils/time";
  import DocumentActions from "./DocumentActions.svelte";
  import { inkSteps, signerNames, type DocumentItem } from "./documents";

  interface Props {
    doc: DocumentItem;
    onchange: () => void;
  }

  let { doc, onchange }: Props = $props();

  let actions = $state<DocumentActions>();

  // The words say what the colour says
  const words = $derived.by(() => {
    if (myTurn(doc)) {
      return t("docs.state.mine");
    }
    const days = unopenedDays(doc, Date.now());
    return days ? t("docs.unopened", { count: days }) : t(`docs.state.${doc.status}`);
  });

  // What has happened last. Of a document that is over only the time: the state says the rest.
  const last = $derived.by(() => {
    if (!doc.last_event) {
      return "";
    }
    const key = `docs.event.${doc.last_event.type.split(".")[1]}`;
    const what = doc.status === "sent" && te(key) ? `${t(key)} ` : "";
    return `${what}${formatMoment(doc.last_event.at)}`;
  });
</script>

<li>
  <span class="mark" data-tone={documentTone(doc, Date.now())}></span>
  <h2>
    <!-- The old status page knows only documents that were sent -->
    {#if doc.status === "draft"}
      {doc.title}
    {:else}
      <a href="/submissions/{encodeURIComponent(doc.id)}/status">{doc.title}</a>
    {/if}
  </h2>
  <div class="line">
    {#if doc.signers.length}
      <InkLine steps={inkSteps(doc)} size="row" />
    {/if}
  </div>
  <p>
    <strong>{words}</strong>
    {#if last}<span>{last}</span>{/if}
    <small>{signerNames(doc)}</small>
  </p>
  <small class="due">
    {#if doc.expires_at && doc.status === "sent"}{t("docs.due", { date: formatDay(doc.expires_at) })}{/if}
  </small>
  <div class="actions">
    <DocumentActions bind:this={actions} {doc} {onchange} />
  </div>
  <Swipe label={actions?.label()} onswipe={() => actions?.act()} />
</li>

<style>
  li {
    position: relative;
    display: grid;
    grid-template-columns: minmax(0, 1.2fr) 160px minmax(0, 1.4fr) 90px auto;
    gap: 14px;
    align-items: center;
    min-height: 58px;
    padding: 8px var(--gutter);
    border-top: 1px solid var(--line);
  }
  li:hover {
    background: var(--hover);
  }
  .mark {
    position: absolute;
    inset: 0 auto 0 0;
    width: 8px;
    background: var(--band);
  }
  h2 {
    min-width: 0;
    font-size: 25px;
  }
  h2 a {
    text-decoration: none;
  }
  h2 a:hover {
    text-decoration: underline;
  }
  p {
    display: flex;
    flex-wrap: wrap;
    gap: 0 8px;
    min-width: 0;
    margin: 0;
    font-size: 14px;
    overflow-wrap: anywhere;
  }
  small {
    font-size: 13px;
    color: var(--text-2);
  }
  p small {
    flex-basis: 100%;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    justify-content: flex-end;
    gap: 12px 6px;
    min-width: 196px;
  }

  @media (max-width: 959px) {
    li {
      grid-template-columns: minmax(0, 1fr) 120px;
      gap: 8px 14px;
      padding-block: 14px;
    }
    p,
    .due,
    .actions {
      grid-column: 1 / -1;
    }
    .due:empty {
      display: none;
    }
    .actions {
      justify-content: flex-start;
    }
  }
</style>
