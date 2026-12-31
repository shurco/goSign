<script lang="ts">
  import type { Files } from "./files.svelte";
  import type { Form, Page } from "./form";
  import { roleTone } from "./roles";

  let { form, page, files }: { form: Form; page: Page; files: Files } = $props();

  const marks = $derived(
    form.fields.flatMap((field) =>
      field.places
        .filter((place) => place.page_id === page.id)
        .map((place) => ({ place, tone: roleTone(form, field.role_id) }))
    )
  );
  const picture = $derived(files.picture(page.file_id));
</script>

<span class="thumb" style:aspect-ratio="1 / {files.ratio(page.file_id)}">
  {#if picture}
    <img src={picture.thumb_url} alt="" loading="lazy" draggable="false" onerror={() => files.refresh()} />
  {/if}
  {#each marks as { place, tone }, index (index)}
    <span
      class="mark"
      data-tone={tone}
      style:left="{place.x * 100}%"
      style:top="{place.y * 100}%"
      style:width="{place.w * 100}%"
      style:height="{place.h * 100}%"
    ></span>
  {/each}
</span>

<style>
  .thumb {
    position: relative;
    display: block;
    width: 100%;
    overflow: hidden;
  }
  img {
    display: block;
    width: 100%;
    height: 100%;
  }
  .mark {
    position: absolute;
    background: color-mix(in srgb, var(--band) 70%, transparent);
  }
</style>
