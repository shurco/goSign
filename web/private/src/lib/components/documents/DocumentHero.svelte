<!-- A document at the top of the list: the one that waits for the user, or the one that nobody opens. -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import Band from "@/ui/Band.svelte";
  import InkLine from "@/ui/InkLine.svelte";
  import { myTurn, unopenedDays } from "@/utils/status";
  import { formatDay } from "@/utils/time";
  import DocumentActions from "./DocumentActions.svelte";
  import { inkSteps, unopenedNames, type DocumentItem } from "./documents";

  interface Props {
    doc: DocumentItem;
    onchange: () => void;
  }

  let { doc, onchange }: Props = $props();

  const mine = $derived(!!myTurn(doc));
  const note = $derived(
    mine
      ? [t("docs.state.mine"), doc.expires_at && t("docs.due", { date: formatDay(doc.expires_at) })]
          .filter(Boolean)
          .join(". ")
      : t("docs.unopenedBy", { count: unopenedDays(doc, Date.now()), name: unopenedNames(doc) })
  );
</script>

<Band tone={mine ? "red" : "yellow"}>
  <div class="hero">
    <div class="about">
      <h2 class={{ large: mine }}><a href="/submissions/{encodeURIComponent(doc.id)}/status">{doc.title}</a></h2>
      <p>{note}</p>
    </div>
    <div class={["actions", { sign: mine }]}>
      <DocumentActions {doc} {onchange} kind="main" signLabel={t("docs.yourSignature")} />
    </div>
  </div>
  {#if mine}
    <div class="line">
      <InkLine steps={inkSteps(doc)} size="band" />
    </div>
  {/if}
</Band>

<style>
  .hero {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
    padding-block: 16px;
  }
  .about {
    min-width: 0;
    flex: 1 1 260px;
  }
  h2 {
    font-size: 52px;
  }
  h2.large {
    font-size: clamp(52px, 11vw, 112px);
  }
  h2 a {
    text-decoration: none;
  }
  p {
    margin: 8px 0 0;
    font: 600 21px/1.15 var(--font-display);
    overflow-wrap: anywhere;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .sign :global(.button) {
    width: 150px;
    height: 150px;
    border-radius: 50%;
    padding: 8px;
    font-size: 32px;
  }
  .line {
    margin-inline: calc(-1 * var(--gutter));
    padding-bottom: 16px;
  }

  @media (max-width: 767.98px) {
    .actions.sign {
      width: 100%;
    }
    .sign :global(.button) {
      width: 100%;
      height: auto;
      border-radius: 25px;
      font-size: 25px;
    }
  }
</style>
