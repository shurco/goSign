<!-- Where the field stands. The answer of a field with several places appears in all of them. -->
<script lang="ts">
  import { tick } from "svelte";
  import { t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";
  import { addPlaces, canLosePlace, placeOnAllPages, removePlace } from "../commands/places";
  import { DEFAULT_CELLS } from "../commands/factory";
  import type { Field, Place } from "../form";
  import { centered } from "../geometry";
  import { sizeOf } from "../placing";
  import type { Screen } from "../screen.svelte";
  import type { Editor } from "../state.svelte";

  interface Props {
    editor: Editor;
    screen: Screen;
    field: Field;
    ratio: number;
  }

  let { editor, screen, field, ratio }: Props = $props();

  const pages = $derived(editor.form.pages);
  const perOption = $derived(field.places.some((place) => place.option_id));

  function title(place: Place): string {
    const index = pages.findIndex((page) => page.id === place.page_id);
    const option = field.options.find((item) => item.id === place.option_id)?.label;
    return [t("layout.page", { number: index + 1 }), pages[index]?.name, option].filter(Boolean).join(", ");
  }

  /** Goes to a place as a press on it would: it is the one that Delete takes. */
  async function goTo(place: Place, index: number): Promise<void> {
    screen.pressed = { fieldId: field.id, index };
    editor.select([field.id]);
    editor.show({ pageId: place.page_id });
    await tick();
    document.querySelector<HTMLElement>(`[data-field="${field.id}"][data-place="${index}"]`)?.focus();
  }

  function addPlace(): void {
    const [first] = field.places;
    const size = first ? { w: first.w, h: first.h } : sizeOf(editor.form, field.type, ratio);
    // A little lower for each one, so a new place does not hide the last
    const point = { x: 0.5, y: 0.5 + field.places.length * size.h };
    const cells = field.type === "cells" ? { cells: first?.cells ?? DEFAULT_CELLS } : {};
    const page_id = screen.currentPage || pages[0].id;
    editor.run(addPlaces(field.id, [{ page_id, ...centered(point, size), ...cells }]), { select: [field.id] });
  }
</script>

<ul>
  {#each field.places as place, index (index)}
    <li>
      <span>{title(place)}</span>
      <Button kind="link" onclick={() => goTo(place, index)}>
        {t("layout.goToPlace")}
      </Button>
      {#if canLosePlace(field)}
        <Button kind="link" onclick={() => editor.run(removePlace(field.id, index))}>{t("layout.removePlace")}</Button>
      {/if}
    </li>
  {:else}
    <li>{t("layout.mark.noPlace")}</li>
  {/each}
</ul>
{#if !perOption}
  <Button kind="small" onclick={addPlace}>{t("layout.newPlace")}</Button>
  <Button kind="small" onclick={() => editor.run(placeOnAllPages(field.id))}>{t("layout.allPages")}</Button>
{/if}

<style>
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0 12px;
  }
  li span {
    flex: 1 1 100%;
  }
</style>
