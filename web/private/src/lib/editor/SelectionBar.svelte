<!-- Over the selected field: whose it is, its type and name, settings, copy and removal -->
<script lang="ts">
  import { untrack } from "svelte";
  import { t } from "@/i18n/index.svelte";
  import Icon from "@/ui/Icon.svelte";
  import { duplicate, placeToRemove, removeSelected } from "./actions";
  import { changeType, updateField } from "./commands/fields";
  import { pressedIndex } from "./commands/places";
  import { FIELD_TYPES, type Field, type FieldType, type Page, type Place } from "./form";
  import { barPosition, boundsOf } from "./geometry";
  import { displayName, NAME_LIMIT } from "./naming";
  import RoleDot from "./RoleDot.svelte";
  import type { Screen } from "./screen.svelte";
  import type { Editor } from "./state.svelte";
  import { TYPE_ICONS } from "./types/icons";

  interface Props {
    editor: Editor;
    screen: Screen;
    page: Page;
    boxes: { field: Field; place: Place; index: number }[];
  }

  let { editor, screen, page, boxes }: Props = $props();

  const own = $derived(boxes.filter((box) => editor.selection.includes(box.field.id)));
  // One bar for the selection, on the page of the field that was selected last
  const last = $derived(editor.selection.at(-1));
  // The place of that field that was pressed last
  const at = $derived.by(() => {
    const field = editor.form.fields.find((item) => item.id === last);
    const index = field ? pressedIndex(field, screen.pressed) : 0;
    return field?.places[index] && { index, page: field.places[index].page_id };
  });
  const shown = $derived(at?.page === page.id && own.length > 0);
  const single = $derived(editor.selection.length === 1 ? own[0]?.field : undefined);

  let width = $state(0);
  let height = $state(0);
  let holder = $state<HTMLElement>();
  let nameInput = $state<HTMLInputElement>();
  // A request from before this bar was made is not for it
  let focused = untrack(() => screen.nameFocus);

  const position = $derived.by(() => {
    const size = holder?.offsetParent?.getBoundingClientRect();
    if (!shown || !size || !screen.pageWidth) {
      return { x: 0, y: 0 };
    }
    const bar = { w: width / size.width, h: height / size.height };
    // A single field with several places has the bar at the pressed one, a group around all of it
    const target = single ? own.filter((box) => box.index === at?.index) : own;
    const others = boxes.filter((box) => !target.includes(box)).map((box) => box.place);
    return barPosition(boundsOf(target.map((box) => box.place)), others, bar);
  });

  $effect(() => {
    if (screen.nameFocus > focused && nameInput) {
      focused = screen.nameFocus;
      nameInput.focus();
      nameInput.select();
    }
  });
</script>

{#if shown}
  <div
    class="bar"
    data-bar
    data-tone="ink"
    role="toolbar"
    aria-label={t("layout.fieldBar")}
    bind:this={holder}
    bind:offsetWidth={width}
    bind:offsetHeight={height}
    style:left="{position.x * 100}%"
    style:top="{position.y * 100}%"
  >
    {#if single}
      <label class="pick">
        <RoleDot form={editor.form} roleId={single.role_id} />
        <select
          aria-label={t("layout.whoFills")}
          value={single.role_id}
          onchange={(event) => editor.run(updateField(single.id, { role_id: event.currentTarget.value }))}
        >
          {#each editor.form.roles as role (role.id)}
            <option value={role.id}>{role.name}</option>
          {/each}
        </select>
      </label>
      <label class="pick">
        <Icon name={TYPE_ICONS[single.type]} size={18} />
        <select
          aria-label={t("layout.fieldType")}
          value={single.type}
          onchange={(event) => editor.run(changeType(single.id, event.currentTarget.value as FieldType))}
        >
          {#each FIELD_TYPES as type (type)}
            <option value={type}>{t(`layout.types.${type}`)}</option>
          {/each}
        </select>
      </label>
      <input
        bind:this={nameInput}
        aria-label={t("layout.fieldName")}
        value={single.name}
        placeholder={displayName(single, editor.form)}
        maxlength={NAME_LIMIT}
        oninput={(event) =>
          editor.run(updateField(single.id, { name: event.currentTarget.value }), {
            merge: { key: `name:${single.id}` }
          })}
        onkeydown={(event) => {
          if (event.key === "Enter" || event.key === "Escape") {
            event.preventDefault(); // the field stays selected
            event.currentTarget.blur();
          }
        }}
        onblur={() => editor.seal()}
      />
      <button type="button" aria-label={t("layout.settings")} onclick={() => (screen.settings = single.id)}>
        <Icon name="settings" size={18} />
      </button>
    {:else}
      <span class="count">{t("layout.fieldsSelected", { count: editor.selection.length })}</span>
      <button type="button" aria-label={t("layout.settings")} onclick={() => (screen.settings = "")}>
        <Icon name="settings" size={18} />
      </button>
    {/if}
    <button type="button" aria-label={t("layout.duplicate")} onclick={() => duplicate(editor, editor.selection)}>
      <Icon name="copy" size={18} />
    </button>
    <button
      type="button"
      aria-label={placeToRemove(editor, screen) ? t("layout.removeThisPlace") : t("common.delete")}
      onclick={() => removeSelected(editor, screen)}
    >
      <Icon name="x" size={18} />
    </button>
  </div>
{/if}

<style>
  .bar {
    position: absolute;
    z-index: 3;
    display: flex;
    align-items: center;
    gap: 2px;
    width: max-content;
    padding: 2px 6px;
    border-radius: 10px;
    color: var(--text);
    background: var(--band);
  }
  .pick {
    position: relative;
    display: grid;
    place-items: center;
    width: 32px;
    height: 32px;
  }
  .pick select {
    position: absolute;
    inset: 0;
    opacity: 0;
    cursor: pointer;
  }
  .pick:focus-within {
    outline: 3px solid var(--on-band);
  }
  input {
    width: 10em;
    min-width: 0;
    border: 1px solid transparent;
    border-radius: 6px;
    font: 600 14px var(--font-text);
    color: inherit;
    background: transparent;
  }
  input::placeholder {
    color: inherit;
  }
  input:focus {
    border-color: var(--on-band);
  }
  .count {
    padding-inline: 8px;
    font-weight: 700;
  }
  button {
    display: grid;
    place-items: center;
    width: 32px;
    height: 32px;
    border: 0;
    color: inherit;
    background: none;
    cursor: pointer;
  }
  @media (pointer: coarse) {
    .pick,
    button {
      width: 44px;
      height: 44px;
    }
  }
</style>
