<!-- A row of a list of things that can be switched off: webhooks and API keys. -->
<script lang="ts">
  import type { Snippet } from "svelte";
  import { t } from "@/i18n/index.svelte";
  import Switch from "./Switch.svelte";

  interface Props {
    name: string;
    /** The state in words, next to the switch */
    status: string;
    enabled: boolean;
    /** The second line */
    children: Snippet;
    /** Between the text and the switch */
    aside?: Snippet;
    actions: Snippet;
  }

  let { name, status, enabled = $bindable(), children, aside, actions }: Props = $props();
</script>

<li>
  <div class="text">
    <b>{name}</b>
    <small>{@render children()}</small>
  </div>
  {@render aside?.()}
  <small>{status}</small>
  <Switch label={t("orgPrefs.enabledLabel", { name })} bind:checked={enabled} />
  {@render actions()}
</li>

<style>
  li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 12px;
    padding-block: 11px;
    border-bottom: 1px solid var(--line);
  }
  .text {
    flex: 1 1 220px;
    min-width: 0;
  }
  b,
  small {
    display: block;
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  small {
    font-size: 13px;
    font-weight: 400;
    color: var(--text-2);
  }
</style>
