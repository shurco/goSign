<!-- Loads a template and gives it the whole window, without the bar of the cabinet -->
<script lang="ts">
  import { onMount, type Snippet } from "svelte";
  import { t } from "@/i18n/index.svelte";
  import { useShell } from "@/composables/useShell.svelte";
  import { loadErrorText } from "@/services/api";
  import { loadTemplate, type TemplateData } from "./api";

  let { id, children }: { id: string; children: Snippet<[TemplateData]> } = $props();

  let template = $state.raw<TemplateData | null>(null);
  let error = $state("");

  useShell(() => ({ bare: true }));

  onMount(async () => {
    try {
      template = await loadTemplate(id);
    } catch (failure) {
      console.error("Failed to load the template:", failure);
      error = loadErrorText(failure);
    }
  });
</script>

<svelte:head>
  <title>{template?.name ?? t("templates.title")} · goSign</title>
</svelte:head>

{#if template}
  {@render children(template)}
{:else}
  <div class="ui wait">
    <p role={error ? "alert" : "status"}>{error || t("common.loading")}</p>
    <a href="/templates">{t("library.allTemplates")}</a>
  </div>
{/if}

<style>
  .wait {
    padding: var(--gutter);
  }
</style>
