<!-- Loads a template and gives it the whole window, without the bar of the cabinet -->
<script lang="ts">
  import { onMount, type Snippet } from "svelte";
  import NoAccess from "@/components/shell/NoAccess.svelte";
  import { useCurrentUser } from "@/composables/useCurrentUser.svelte";
  import { t } from "@/i18n/index.svelte";
  import { useShell } from "@/composables/useShell.svelte";
  import { loadErrorText } from "@/services/api";
  import Button from "@/ui/Button.svelte";
  import { can } from "@/utils/can";
  import { loadTemplate, type TemplateData } from "./api";

  interface Props {
    id: string;
    /** Only those who can change the template get the screen, the others are led to the view. */
    editing?: boolean;
    children: Snippet<[TemplateData]>;
  }

  let { id, editing = false, children }: Props = $props();

  const currentUser = useCurrentUser();
  const allowed = $derived(!editing || can("template.write"));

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
  <title>{template?.name ?? t("templates.title")} · Firmisto</title>
</svelte:head>

{#if currentUser.profile && !allowed}
  <div class="ui">
    <NoAccess title={t("prefs.noAccess")}>
      <Button href="/templates/{id}/view">{t("library.view")}</Button>
      <a href="/templates">{t("library.allTemplates")}</a>
    </NoAccess>
  </div>
{:else if template && allowed}
  {@render children(template)}
{:else}
  <div class="ui wait">
    <p role={error ? "alert" : "status"}>
      {error || (currentUser.loadFailed ? t("errors.loadFailed") : t("common.loading"))}
    </p>
    <a href="/templates">{t("library.allTemplates")}</a>
  </div>
{/if}

<style>
  .wait {
    padding: var(--gutter);
  }
</style>
