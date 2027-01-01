<!--
  One step of the list: a row that opens its body in place. The body stays on the page once it was
  open, so that what is typed in it is not lost.
-->
<script lang="ts">
  import type { Snippet } from "svelte";
  import { t } from "@/i18n/index.svelte";
  import type { StepId, StepState } from "./steps";

  interface Props {
    id: StepId;
    state: StepState;
    open: boolean;
    opened: boolean;
    ontoggle: () => void;
    children: Snippet;
  }

  let { id, state, open, opened, ontoggle, children }: Props = $props();
</script>

<li data-step={id}>
  <h2>
    <button type="button" aria-expanded={open} onclick={ontoggle}>
      <span class={["mark", { done: state.done }]} aria-hidden="true"></span>
      <span>
        <span class="name">{t(`setup.steps.${id}.title`)}</span>
        <span class="text">{state.text}</span>
      </span>
      <em>{state.done ? t("setup.next.ready") : t(open ? "setup.next.close" : "setup.next.open")}</em>
    </button>
  </h2>
  {#if opened}
    <div class={["pane", id]} hidden={!open}>
      {@render children()}
    </div>
  {/if}
</li>

<style>
  li {
    border-bottom: 1px solid var(--line);
  }
  h2 {
    margin: 0;
  }
  button {
    display: grid;
    grid-template-columns: 10px minmax(0, 1fr) auto;
    align-items: center;
    gap: 18px;
    width: 100%;
    min-height: 76px;
    padding: 0 var(--gutter) 0 0;
    border: 0;
    background: none;
    color: inherit;
    text-align: left;
    cursor: pointer;
  }
  button:hover {
    background: color-mix(in srgb, var(--ink) 6%, transparent);
  }
  button[aria-expanded="true"] {
    background: var(--ink);
    color: var(--paper);
  }
  .mark {
    align-self: stretch;
  }
  .mark.done {
    background: var(--mint);
  }
  .name {
    display: block;
    font: 800 40px/0.95 var(--font-display);
  }
  .text {
    display: block;
    font: 400 14px/1.4 var(--font-text);
    color: var(--text-2);
    overflow-wrap: anywhere;
  }
  button[aria-expanded="true"] .text {
    color: inherit;
  }
  em {
    font: 800 21px/1 var(--font-display);
    font-style: normal;
    white-space: nowrap;
  }

  .pane {
    display: grid;
    gap: 14px;
    max-width: 760px;
    padding: 20px var(--gutter) 24px;
  }
  /* The headings of the forms of the settings, as in the settings */
  .pane :global(h2) {
    margin-bottom: 10px;
    font-size: 32px;
  }
  /* The band of the invitations has margins of its own */
  .pane.team {
    padding: 8px 0;
  }

  @media (max-width: 767.98px) {
    button {
      grid-template-columns: 8px minmax(0, 1fr) auto;
      gap: 12px;
      min-height: 68px;
    }
    .name {
      font-size: 32px;
    }
  }
</style>
