<!-- The pages of the document with the answers on them. A strip shows only the place of the question. -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import { fileUrl } from "@/services/api-base";
  import { marksFor } from "./marks";
  import type { PortalState } from "./state.svelte";

  let { portal, current, strip = false }: { portal: PortalState; current?: string; strip?: boolean } = $props();

  const form = $derived(portal.data!.form!);
  const pages = $derived(portal.data!.pages ?? []);
  const place = $derived(form.fields.find((field) => field.id === current)?.places[0]);
  const shown = $derived(strip ? pages.filter((page) => page.id === place?.page_id) : pages);
  const middle = $derived(place ? (place.y + place.h / 2) * 100 : 0);

  const percent = (part: number) => `${part * 100}%`;
</script>

<div class={["document", { strip }]}>
  {#each shown as sheet (sheet.id)}
    <div class="page" style:aspect-ratio="{sheet.width} / {sheet.height}" style:--middle="{middle}%">
      <img
        src={fileUrl(sheet.preview_url)}
        alt={t("portal.document.page", { n: pages.indexOf(sheet) + 1, total: pages.length })}
        onerror={() => portal.refreshPages()}
      />
      {#each marksFor(form, portal.answers, sheet.id, current) as mark, i (i)}
        <span
          class={["mark", { current: mark.current }]}
          style:left={percent(mark.place.x)}
          style:top={percent(mark.place.y)}
          style:width={percent(mark.place.w)}
          style:height={percent(mark.place.h)}
          aria-hidden="true"
        >
          {#if mark.image}<img src={mark.image} alt="" />{:else}{mark.text}{/if}
        </span>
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
    height: 160px;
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
    transform: translateY(calc(80px - var(--middle)));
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
  .mark img {
    width: 100%;
    height: 100%;
    object-fit: contain;
  }
  .current {
    outline: 3px solid var(--yellow);
    background: color-mix(in srgb, var(--yellow) 60%, transparent);
  }
</style>
