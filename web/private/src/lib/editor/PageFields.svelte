<!-- The fields of one page, the lines of a move and the bar of the selection -->
<script lang="ts">
  import { pressedIndex } from "./commands/places";
  import FieldBox from "./FieldBox.svelte";
  import type { Page, Place } from "./form";
  import PhoneCross from "./PhoneCross.svelte";
  import SelectionBar from "./SelectionBar.svelte";
  import type { Screen } from "./screen.svelte";
  import type { Editor } from "./state.svelte";
  import ValueInput from "./ValueInput.svelte";

  interface Props {
    editor: Editor;
    screen: Screen;
    page: Page;
  }

  let { editor, screen, page }: Props = $props();

  const form = $derived(editor.form);
  const boxes = $derived.by(() => {
    const changed: Record<string, Place> = Object.fromEntries(
      (screen.preview?.changes ?? []).map((change) => [`${change.fieldId}:${change.index}`, change.place])
    );
    return form.fields.flatMap((field) =>
      field.places
        .map((own, index) => ({
          field,
          index,
          key: `${field.id}:${index}`,
          place: changed[`${field.id}:${index}`] ?? own
        }))
        .filter((box) => box.place.page_id === page.id)
    );
  });
  const guides = $derived(screen.preview?.guides.pageId === page.id ? screen.preview.guides : null);
  const typed = $derived(
    boxes.find((box) => box.field.id === screen.editing?.fieldId && box.index === screen.editing.index)
  );
  const crossed = $derived(
    screen.narrow && !screen.preview && editor.selection.length === 1
      ? boxes.find(
          (box) => box.field.id === editor.selection[0] && box.index === pressedIndex(box.field, screen.pressed)
        )
      : undefined
  );
  const frame = $derived(screen.frame?.pageId === page.id ? screen.frame.rect : null);
</script>

{#each boxes as { field, index, key, place } (key)}
  <FieldBox {form} {field} {place} {index} editable selected={editor.selection.includes(field.id)} />
{/each}
{#if typed}
  {#key typed.key}
    <ValueInput {editor} field={typed.field} place={typed.place} onclose={() => (screen.editing = null)} />
  {/key}
{/if}
{#if crossed}
  <PhoneCross {editor} {screen} place={crossed.place} />
{/if}
{#if guides?.x !== undefined}
  <span class="guide upright" style:left="{guides.x * 100}%"></span>
{/if}
{#if guides?.y !== undefined}
  <span class="guide level" style:top="{guides.y * 100}%"></span>
{/if}
{#if frame}
  <span
    class="frame"
    style:left="{frame.x * 100}%"
    style:top="{frame.y * 100}%"
    style:width="{frame.w * 100}%"
    style:height="{frame.h * 100}%"
  ></span>
{/if}
{#if !screen.preview && !screen.narrow}
  <SelectionBar {editor} {screen} {page} {boxes} />
{/if}

<style>
  .guide,
  .frame {
    position: absolute;
    pointer-events: none;
    z-index: 2;
  }
  .upright {
    top: 0;
    bottom: 0;
    border-left: 1px solid var(--red);
  }
  .level {
    left: 0;
    right: 0;
    border-top: 1px solid var(--red);
  }
  .frame {
    border: 1px dashed var(--ink);
  }
</style>
