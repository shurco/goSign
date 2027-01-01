<!--
  What works on the server. A wide window has the list beside the steps, a phone has it folded above
  them.
-->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";
  import { CHECKS, type ServerStatus } from "./steps";

  interface Props {
    /** Absent while it loads, null after a failure */
    status: ServerStatus | null | undefined;
    onretry: () => void;
  }

  let { status, onretry }: Props = $props();

  const checks = $derived(
    status
      ? CHECKS.map((name) => {
          const { status: mark, code } = status[name];
          return { name, mark, text: t(`setup.checks.${name}.${code ?? "ok"}`) };
        })
      : []
  );
  const notes = $derived(checks.filter((check) => check.mark !== "ok"));
  const worst = $derived(notes.find((check) => check.mark === "error")?.mark ?? notes[0]?.mark ?? "ok");
  const summary = $derived(notes.length ? t("setup.server.notes", { count: notes.length }) : t("setup.server.ok"));
</script>

{#snippet list()}
  <ul>
    {#each checks as { name, mark, text } (name)}
      <li data-check={name}>
        <span class={["dot", mark]} aria-hidden="true"></span>
        <b>{t(`setup.checks.${name}.name`)}</b>
        <span class="text">{text}</span>
      </li>
    {/each}
  </ul>
{/snippet}

<aside aria-label={t("setup.server.title")}>
  {#if status}
    <div class="wide">
      <h2>{summary}</h2>
      {@render list()}
    </div>
    <details class="narrow">
      <summary><span class={["dot", worst]} aria-hidden="true"></span>{summary}</summary>
      {@render list()}
    </details>
  {:else if status === null}
    <p role="alert">{t("setup.server.failed")}</p>
    <Button kind="small" onclick={onretry}>{t("prefs.retry")}</Button>
  {:else}
    <p role="status">{t("common.loading")}</p>
  {/if}
</aside>

<style>
  aside {
    min-width: 0;
    padding: 18px var(--gutter) 30px;
    border-left: 1px solid var(--line);
  }
  h2 {
    margin-bottom: 8px;
    font-size: 34px;
  }
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: grid;
    grid-template-columns: 12px minmax(0, 1fr);
    align-items: center;
    gap: 4px 10px;
    padding-block: 10px;
    border-bottom: 1px solid var(--line);
  }
  b {
    font-weight: 600;
  }
  .text {
    grid-column: 2;
    font-size: 14px;
    color: var(--text-2);
    overflow-wrap: anywhere;
  }
  p {
    margin: 0 0 10px;
  }
  .dot {
    flex: none;
    box-sizing: border-box;
    width: 12px;
    height: 12px;
    border: 1.5px solid var(--ink);
    border-radius: 50%;
  }
  .ok {
    background: var(--mint);
  }
  .warning {
    background: var(--yellow);
  }
  .error {
    background: var(--red);
  }

  .narrow {
    display: none;
    border-block: 2px solid var(--ink);
  }
  summary {
    display: flex;
    align-items: center;
    gap: 8px;
    min-height: 44px;
    font: 800 22px/1 var(--font-display);
    cursor: pointer;
  }

  @media (max-width: 767.98px) {
    aside {
      padding-block: 6px;
      border-left: 0;
      border-bottom: 1px solid var(--line);
    }
    .wide {
      display: none;
    }
    .narrow {
      display: block;
    }
  }
</style>
