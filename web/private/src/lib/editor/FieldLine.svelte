<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import Icon from "@/ui/Icon.svelte";
  import { requestRemoval } from "./actions";
  import type { Field } from "./form";
  import { marksOf } from "./marks";
  import { displayName } from "./naming";
  import type { Screen } from "./screen.svelte";
  import type { Editor } from "./state.svelte";
  import { TYPE_ICONS } from "./types/icons";

  interface Props {
    editor: Editor;
    screen: Screen;
    field: Field;
    repeated: ReadonlySet<string>;
    onshift: (by: -1 | 1) => void;
  }

  let { editor, screen, field, repeated, onshift }: Props = $props();

  const name = $derived(displayName(field, editor.form));
  const marks = $derived(marksOf(field, repeated));
  const selected = $derived(editor.selection.includes(field.id));

  function open(event?: MouseEvent): void {
    const others = editor.selection.filter((id) => id !== field.id);
    screen.pressed = null;
    editor.select(event?.shiftKey ? (selected ? others : [...others, field.id]) : [field.id]);
    editor.show({ fieldId: field.id });
  }

  function onkeydown(event: KeyboardEvent): void {
    if (event.altKey && (event.key === "ArrowUp" || event.key === "ArrowDown")) {
      event.preventDefault();
      event.stopPropagation(); // Alt and arrows change the size of a field on a page
      onshift(event.key === "ArrowUp" ? -1 : 1);
    }
  }
</script>

<div class={["line", { selected, optional: !field.required }]}>
  <button type="button" class="open" data-line={field.id} aria-pressed={selected} onclick={open} {onkeydown}>
    <Icon name={TYPE_ICONS[field.type]} size={18} />
    <span>
      {name}
      {#if marks.length}<small>{marks.join(", ")}</small>{/if}
    </span>
  </button>
  <button
    type="button"
    class="tool"
    aria-label="{t('layout.settings')}: {name}"
    onclick={() => {
      open();
      screen.settings = field.id;
    }}
  >
    <Icon name="settings" size={18} />
  </button>
  <button
    type="button"
    class="tool"
    aria-label="{t('common.delete')}: {name}"
    onclick={() => requestRemoval(editor, screen, [field.id])}
  >
    <Icon name="x" size={18} />
  </button>
  {#if !field.places.length && !screen.narrow}
    <button
      type="button"
      class="put"
      data-arms={field.id}
      aria-label="{t('layout.placeOnPage')}: {name}"
      onclick={() => {
        editor.select([field.id]);
        screen.armFor(field);
      }}
    >
      {t("layout.placeOnPage")}
    </button>
  {/if}
</div>

<style>
  .line {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    min-height: 40px;
    border: 1px solid transparent;
    border-radius: 10px;
    background: var(--paper);
  }
  .optional {
    border: 1px dashed var(--ink-2);
  }
  .selected {
    border-color: var(--ink);
    box-shadow: inset 4px 0 var(--ink);
  }
  button {
    border: 0;
    color: var(--ink);
    background: none;
    cursor: pointer;
  }
  .open {
    display: flex;
    flex: 1;
    align-items: center;
    gap: 8px;
    min-width: 0;
    min-height: 40px;
    padding: 4px 10px;
    text-align: left;
    font: 600 14px var(--font-text);
    overflow-wrap: anywhere;
  }
  .put {
    flex: 1 0 100%;
    min-height: 32px;
    padding-left: 36px;
    text-align: left;
    font: 600 13px var(--font-text);
    text-decoration: underline;
  }
  small {
    display: block;
    font-weight: 400;
    color: var(--ink-2);
  }
  .tool {
    display: grid;
    flex: none;
    place-items: center;
    width: 36px;
    height: 40px;
  }
  @media (pointer: coarse) {
    .put {
      min-height: 44px;
    }
    .tool {
      width: 44px;
      height: 44px;
    }
  }
</style>
