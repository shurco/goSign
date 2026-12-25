<script lang="ts" module>
  export type LoadState = "loading" | "loaded" | "failed";
</script>

<script lang="ts">
  import type { Snippet } from "svelte";
  import { t } from "@/i18n/index.svelte";
  import Alert from "@/components/ui/Alert.svelte";

  let { loadState, children }: { loadState: LoadState; children: Snippet } = $props();
</script>

<!-- Until the stored settings are here the form has only defaults, and saving would write them. -->
{#if loadState === "failed"}
  <Alert variant="error">{t("settings.loadError")}</Alert>
{:else}
  <fieldset class="min-w-0" disabled={loadState === "loading"}>
    {@render children()}
  </fieldset>
{/if}
