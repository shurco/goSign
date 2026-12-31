<!-- A field on a page -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import Icon from "@/ui/Icon.svelte";
  import FieldText from "./FieldText.svelte";
  import { hasTextLook } from "./commands/factory";
  import { SIGNING_DATE, type Field, type Form, type Place } from "./form";
  import { displayName } from "./naming";
  import { roleTone } from "./roles";
  import { TYPE_ICONS } from "./types/icons";

  interface Props {
    form: Form;
    field: Field;
    place: Place;
    /** Index of the place in the field */
    index: number;
    selected?: boolean;
    /** The box takes the focus and can be moved */
    editable?: boolean;
  }

  let { form, field, place, index, selected = false, editable = false }: Props = $props();

  const name = $derived(displayName(field, form));
  const page = $derived(form.pages.findIndex((item) => item.id === place.page_id) + 1);
  const spoken = $derived(
    t("layout.fieldSpoken", {
      name,
      type: t(`layout.types.${field.type}`),
      signer: form.roles.find((role) => role.id === field.role_id)?.name ?? "",
      page
    })
  );
  /** The value of the author as it will be printed */
  const sample = $derived(
    hasTextLook(field.type) && field.type !== "cells" && field.default !== SIGNING_DATE
      ? String(field.default || "")
      : ""
  );
  const option = $derived(field.options.find((item) => item.id === place.option_id)?.label);
</script>

<!-- svelte-ignore a11y_no_noninteractive_tabindex (it has a tab stop only as a button) -->
<div
  class={["box", { selected, optional: !field.required }]}
  data-tone={roleTone(form, field.role_id)}
  data-field={field.id}
  data-place={index}
  role={editable ? "button" : "img"}
  tabindex={editable ? 0 : undefined}
  aria-pressed={editable ? selected : undefined}
  aria-label={spoken}
  style:left="{place.x * 100}%"
  style:top="{place.y * 100}%"
  style:width="{place.w * 100}%"
  style:height="{place.h * 100}%"
>
  {#if field.type === "cells"}
    <span class="cells" style:--cells={place.cells ?? 1}></span>
  {:else if sample}
    <FieldText look={field.look} text={sample} />
  {:else}
    <span class="name"><Icon name={TYPE_ICONS[field.type]} size={14} />{option ?? name}</span>
  {/if}
  {#if selected && editable}
    {#if field.type === "cells"}
      <span class="handle divider" style:--cells={place.cells ?? 1} data-cells aria-hidden="true"></span>
    {/if}
    <span class="handle" data-resize aria-hidden="true"></span>
  {/if}
</div>

<style>
  .box {
    position: absolute;
    box-sizing: border-box;
    display: flex;
    align-items: center;
    border: 1px solid var(--edge);
    border-radius: 3px;
    background: color-mix(in srgb, var(--band) 18%, transparent);
    color: var(--ink);
    --edge: var(--band);
  }
  /* Yellow and mint are too pale for a line on paper */
  .box[data-tone="yellow"],
  .box[data-tone="mint"] {
    --edge: color-mix(in srgb, var(--band) 55%, var(--ink));
  }
  .optional {
    border-style: dashed;
  }
  .selected {
    border-width: 3px;
    z-index: 1;
    touch-action: none;
  }
  .name {
    display: flex;
    align-items: center;
    gap: 4px;
    min-width: 0;
    overflow: hidden;
    padding-inline: 4px;
    font-size: 12px;
    white-space: nowrap;
  }
  .cells {
    width: 100%;
    height: 100%;
    background: repeating-linear-gradient(
      to right,
      transparent 0 calc(100% / var(--cells) - 1px),
      var(--edge) calc(100% / var(--cells) - 1px) calc(100% / var(--cells))
    );
  }
  .handle {
    position: absolute;
    right: -8px;
    bottom: -8px;
    width: 14px;
    height: 14px;
    border: 2px solid var(--edge);
    border-radius: 50%;
    background: var(--paper);
    cursor: nwse-resize;
    touch-action: none;
  }
  /* Under the line of the first cell, and never where the handle of the size is */
  .divider {
    right: auto;
    left: min(100% / var(--cells), 100% - 48px);
    margin-left: -8px;
    cursor: ew-resize;
  }
  @media (max-width: 767.98px) {
    .handle {
      display: none;
    }
    .selected {
      touch-action: auto;
    }
  }
  /* A finger needs 44 px */
  @media (pointer: coarse) {
    .handle::after {
      content: "";
      position: absolute;
      inset: -17px;
    }
  }
</style>
