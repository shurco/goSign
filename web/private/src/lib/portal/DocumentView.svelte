<!-- The pages of the document with the answers on them. A strip shows only the place of the question. -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import { fileUrl } from "@/services/api-base";
  import { questionTitle } from "./display";
  import { marksFor, type Mark } from "./marks";
  import type { PortalState } from "./state.svelte";

  let { portal, current, strip = false }: { portal: PortalState; current?: string; strip?: boolean } = $props();

  const form = $derived(portal.data!.form!);
  const pages = $derived(portal.data!.pages ?? []);
  const place = $derived(form.fields.find((field) => field.id === current)?.places[0]);
  const shown = $derived(strip ? pages.filter((page) => page.id === place?.page_id) : pages);
  const middle = $derived(place ? (place.y + place.h / 2) * 100 : 0);
  const asked = $derived(new Set(portal.questions.map((step) => step.key)));
  // The strip is one button itself, and before the name there are no questions
  const tappable = $derived(!strip && portal.steps[0]?.kind !== "identify");

  const percent = (part: number) => `${part * 100}%`;
</script>

{#snippet placed(mark: Mark, tap: boolean)}
  <svelte:element
    this={tap ? "button" : "span"}
    class={["mark", { current: mark.current, own: mark.own }]}
    style:left={percent(mark.place.x)}
    style:top={percent(mark.place.y)}
    style:width={percent(mark.place.w)}
    style:height={percent(mark.place.h)}
    type={tap ? "button" : undefined}
    role={tap ? "button" : undefined}
    aria-label={tap ? questionTitle(mark.field, form) : undefined}
    aria-hidden={tap ? undefined : "true"}
    onclick={tap ? () => portal.openQuestion(mark.field.id) : undefined}
  >
    {#if mark.image}
      <img src={mark.image} alt="" />
    {:else if mark.own && mark.empty}
      <span class="name">{questionTitle(mark.field, form)}</span>
    {:else}
      {mark.text}
    {/if}
  </svelte:element>
{/snippet}

<div class={["document", { strip }]}>
  {#each shown as sheet (sheet.id)}
    <div class="page" style:aspect-ratio="{sheet.width} / {sheet.height}" style:--middle="{middle}%">
      <img
        src={fileUrl(sheet.preview_url)}
        alt={t("portal.document.page", { n: pages.indexOf(sheet) + 1, total: pages.length })}
        onerror={() => portal.refreshPages()}
      />
      {#each marksFor(form, portal.answers, sheet.id, current, asked) as mark, i (i)}
        {@render placed(mark, tappable && mark.own)}
      {/each}
    </div>
  {/each}
</div>

<style>
  .document {
    display: flex;
    flex-direction: column;
    gap: 12px;
    min-width: 0;
  }
  .strip {
    height: var(--strip, 160px);
    overflow: hidden;
    background: var(--paper);
  }
  .page {
    position: relative;
    container-type: inline-size;
    width: 100%;
    flex: none;
    background: var(--paper);
  }
  .strip .page {
    transform: translateY(calc(var(--strip, 160px) / 2 - var(--middle)));
  }
  .page > img {
    display: block;
    width: 100%;
    height: 100%;
  }
  .mark {
    position: absolute;
    display: flex;
    align-items: center;
    overflow: hidden;
    font: 600 2.4cqw/1.1 var(--font-text);
    color: var(--ink);
    white-space: nowrap;
  }
  button.mark {
    margin: 0;
    padding: 0;
    border: 0;
    text-align: left;
    background: none;
    cursor: pointer;
  }
  .own {
    outline: 2px dashed var(--ink);
  }
  .name {
    color: var(--ink-2);
  }
  .mark img {
    width: 100%;
    height: 100%;
    object-fit: contain;
  }
  .mark.current {
    outline: 3px solid var(--yellow);
    background: color-mix(in srgb, var(--yellow) 60%, transparent);
  }
</style>
