<!-- The address of the server is a setting of the installation: the step shows it and says how to change it. -->
<script lang="ts">
  import type { Snippet } from "svelte";
  import { t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";

  interface Props {
    url: string;
    insecure: boolean;
    onright: () => void;
    /** What stands beside the button */
    actions: Snippet;
  }

  let { url, insecure, onright, actions }: Props = $props();
</script>

<p class="url">{url}</p>
<p>{t("setup.address.text")}</p>
{#if insecure}
  <p class="warning">{t("setup.address.insecure")}</p>
{/if}
<p class="how">{t("setup.address.how")}</p>
<div class="buttons">
  <Button onclick={onright}>{t("setup.address.right")}</Button>
  {@render actions()}
</div>

<style>
  p {
    margin: 0;
  }
  .url {
    font: 800 clamp(30px, 4.4vw, 52px) / 1 var(--font-display);
    overflow-wrap: anywhere;
  }
  .warning {
    font-weight: 600;
  }
  .how {
    max-width: 62ch;
    font-size: 14px;
    color: var(--text-2);
  }
  .buttons {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px;
  }
</style>
