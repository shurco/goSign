<!-- What the check has found in a file: the four lines, who signed and the hash. -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import { formatMoment } from "@/utils/time";
  import { checkRows, type FileReport } from "./report";
  import SignatureDetails from "./SignatureDetails.svelte";

  let { report }: { report: FileReport } = $props();

  const rows = $derived(
    checkRows(report).map((row) => {
      const params = { name: row.name, date: row.at && formatMoment(row.at) };
      return { ...row, title: t(`verify.rows.${row.key}`, params), hint: t(`verify.rows.${row.key}Hint`, params) };
    })
  );
  const MARKS = { passed: "✓", failed: "×", unknown: "?" };
</script>

{#if rows.length}
  <ul class="rows">
    {#each rows as row (row.key)}
      <li data-mark={row.mark}>
        <span class="mark" aria-hidden="true">{MARKS[row.mark]}</span>
        <span>
          <b>{row.title}</b>
          {row.hint}
        </span>
      </li>
    {/each}
  </ul>
{/if}

{#if report.signatures.length}
  <ul class="signers">
    {#each report.signatures as signature, index (index)}
      <SignatureDetails {signature} />
    {/each}
  </ul>
{/if}

{#if report.sha256}
  <dl>
    <dt>{t("verify.fileSha256")}</dt>
    <dd>{report.sha256}</dd>
  </dl>
{/if}

<style>
  ul {
    margin: 0 0 16px;
    padding: 0;
    list-style: none;
  }

  .rows li {
    display: grid;
    grid-template-columns: 30px 1fr;
    gap: 10px;
    padding: 12px 0;
    border-bottom: 2px solid var(--line);
  }
  .mark {
    font: 800 30px/1 var(--font-display);
  }
  [data-mark="failed"] .mark {
    color: var(--red);
  }
  b {
    display: block;
    font: 800 26px/1.05 var(--font-display);
    overflow-wrap: anywhere;
  }

  dl {
    margin: 0 0 16px;
  }
  dt {
    color: var(--text-2);
  }
  dd {
    margin: 0;
    font-family: ui-monospace, monospace;
    overflow-wrap: anywhere;
  }
</style>
