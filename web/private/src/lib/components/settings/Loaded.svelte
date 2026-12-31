<!-- What a section shows while its data loads, and after a failure. The page keeps the data. -->
<script lang="ts">
  import { onMount, type Snippet } from "svelte";
  import { t } from "@/i18n/index.svelte";
  import { loadErrorText } from "@/services/api";
  import Button from "@/ui/Button.svelte";

  let { load, children }: { load: () => Promise<void>; children: Snippet } = $props();

  let ready = $state(false);
  let failure = $state("");

  /** Loads again. What is on the screen stays until the answer is there. */
  export async function reload(): Promise<void> {
    try {
      await load();
      ready = true;
      failure = "";
    } catch (error) {
      console.error("Failed to load a section of the settings:", error);
      failure = loadErrorText(error);
    }
  }

  onMount(reload);
</script>

{#if failure}
  <p role="alert">{failure}</p>
  <Button kind="small" onclick={reload}>{t("prefs.retry")}</Button>
{/if}
{#if ready}
  {@render children()}
{:else if !failure}
  <p role="status">{t("common.loading")}</p>
{/if}
