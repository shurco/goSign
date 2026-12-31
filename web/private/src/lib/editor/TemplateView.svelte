<!-- The template as it is: the same pages and fields, and who fills what. Nothing changes here. -->
<script lang="ts">
  import { goto } from "$app/navigation";
  import { t } from "@/i18n/index.svelte";
  import { useCurrentUser } from "@/composables/useCurrentUser.svelte";
  import Button from "@/ui/Button.svelte";
  import Icon from "@/ui/Icon.svelte";
  import { loadTemplate, type TemplateData } from "./api";
  import Canvas from "./Canvas.svelte";
  import FieldBox from "./FieldBox.svelte";
  import { createFiles } from "./files.svelte";
  import PageRail from "./PageRail.svelte";
  import PageSheet from "./PageSheet.svelte";
  import { Screen } from "./screen.svelte";
  import { createEditor } from "./state.svelte";
  import WhoFills from "./WhoFills.svelte";
  import ZoomControl from "./ZoomControl.svelte";

  let { template }: { template: TemplateData } = $props();

  // svelte-ignore state_referenced_locally
  const { id, content, name, documents } = template;
  // Only to show: no command of this screen changes the form
  const editor = createEditor({ ...content, title: name });
  const screen = new Screen();
  const files = createFiles(documents ?? [], async () => (await loadTemplate(id)).documents ?? []);
  const currentUser = useCurrentUser();
  const form = editor.form;
</script>

<svelte:window onbeforeprint={() => (screen.printing = true)} onafterprint={() => (screen.printing = false)} />

<div class="view ui">
  <header data-tone="lilac">
    <a href="/templates" aria-label={t("common.back")}><Icon name="arrow-left" size={22} /></a>
    <div class="title">
      <h1>{name}</h1>
      <span>{t("layout.viewOnly")}</span>
    </div>
    <span class="wide"><ZoomControl {screen} /></span>
    {#if currentUser.canCreate}
      <Button kind="small" href="/templates/{id}/edit">{t("common.edit")}</Button>
      <Button onclick={() => goto(`/documents/new?template=${id}`)}>{t("shell.send")}</Button>
    {/if}
  </header>
  <div class="body">
    {#if form.pages.length}
      <div class="rail"><PageRail {editor} {screen} {files} /></div>
      <Canvas {editor} {screen}>
        {#each form.pages as page, index (page.id)}
          <PageSheet {page} number={index + 1} width={screen.pageWidth} {files}>
            {#each form.fields as field (field.id)}
              {#each field.places as place, at (at)}
                {#if place.page_id === page.id}
                  <FieldBox {form} {field} {place} index={at} />
                {/if}
              {/each}
            {/each}
          </PageSheet>
        {/each}
      </Canvas>
    {:else}
      <p class="empty">{t("layout.noPages")}</p>
    {/if}
    <WhoFills {editor} />
  </div>
</div>

<style>
  .view {
    display: flex;
    flex-direction: column;
    height: 100%;
    overflow: hidden;
  }
  header {
    display: flex;
    flex: none;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px;
    padding: 6px 14px;
    color: var(--text);
    background: var(--band);
  }
  .title {
    display: flex;
    flex: 1 1 12em;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 4px 14px;
    min-width: 0;
  }
  h1 {
    font-size: 28px;
  }
  .body {
    display: flex;
    flex: 1;
    min-height: 0;
    background: var(--line);
  }
  .rail {
    display: flex;
  }
  .empty {
    flex: 1;
    padding: var(--gutter);
  }
  @media (max-width: 767.98px) {
    .wide,
    .rail {
      display: none;
    }
    .body {
      flex-direction: column;
    }
  }
  @media print {
    header,
    .rail,
    .body > :global(aside) {
      display: none;
    }
    .view,
    .body {
      display: block;
      height: auto;
      overflow: visible;
      background: none;
    }
    .body :global([data-canvas]) {
      overflow: visible;
    }
    .body :global([data-page]) {
      break-inside: avoid;
      box-shadow: none;
      print-color-adjust: exact;
    }
  }
</style>
