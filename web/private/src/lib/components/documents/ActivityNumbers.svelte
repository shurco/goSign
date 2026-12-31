<!-- The numbers of the organization: what has become of the documents that were sent. -->
<script lang="ts">
  import { getLocale, t } from "@/i18n/index.svelte";
  import type { InkStep } from "@/ui/ink";
  import InkLine from "@/ui/InkLine.svelte";
  import { lineSteps, shares, type Shares, type Stats } from "./activity";

  let { stats }: { stats: Stats } = $props();

  const parts = $derived(shares(stats));
  const number = (value: number) => new Intl.NumberFormat(getLocale()).format(value);
  const share = $derived(
    new Intl.NumberFormat(getLocale(), { style: "percent" }).format(parts.signed / (stats.total_submissions || 1))
  );

  const columns: { key: keyof Shares; state: InkStep["state"]; note: string }[] = $derived([
    { key: "signed", state: "done", note: t("docs.numbers.signedNote", { share }) },
    { key: "working", state: "open", note: t("docs.numbers.workingNote") },
    { key: "unopened", state: "waiting", note: t("docs.numbers.unopenedNote") },
    { key: "closed", state: "declined", note: t("docs.numbers.closedNote") }
  ]);
</script>

<div class="head">
  <h1>
    {stats.total_submissions
      ? t("docs.numbers.sent", { total: number(stats.total_submissions) })
      : t("docs.numbers.nothingSent")}
  </h1>
  <p>
    {t("docs.numbers.templates", { count: stats.total_templates })},
    {t("docs.numbers.signers", { count: stats.total_submitters })}
  </p>
</div>

{#if stats.total_submissions}
  <!-- The words below say what the lines show -->
  <div class="line">
    <InkLine steps={lineSteps(parts)} size="band" names={false} label="" />
  </div>
  <ul>
    {#each columns as column (column.key)}
      <li>
        <div class="mark">
          <InkLine steps={[{ label: column.key, state: column.state }]} size="row" label="" />
        </div>
        <b>{number(parts[column.key])}</b>
        <strong>{t(`docs.numbers.${column.key}`)}</strong>
        <small>{column.note}</small>
      </li>
    {/each}
  </ul>
{/if}

<style>
  .head {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    justify-content: space-between;
    gap: 6px 24px;
  }
  h1 {
    font-size: clamp(64px, 10vw, 112px);
  }
  p {
    margin: 0;
    padding-bottom: 8px;
    font: 600 23px/1.05 var(--font-display);
  }
  .line {
    margin: 22px calc(-1 * var(--gutter)) 0;
  }
  ul {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: 14px 20px;
    margin: 22px 0 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: flex;
    flex-direction: column;
    gap: 4px;
    overflow-wrap: anywhere;
  }
  .mark {
    width: 56px;
  }
  b {
    font: 800 clamp(52px, 7vw, 76px) / 0.9 var(--font-display);
  }
  strong {
    font-weight: 600;
    line-height: 1.25;
  }
  small {
    font-size: 14px;
  }

  @media (max-width: 767.98px) {
    ul {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
    /* A cell of the line is narrow on a phone */
    .line :global(svg) {
      stroke-width: 3px;
    }
  }
</style>
