<!-- The input over a field on a page. Enter and leaving it write the value, Escape does not. -->
<script lang="ts">
  import { untrack } from "svelte";
  import { t } from "@/i18n/index.svelte";
  import { valuePasses } from "./checks";
  import { DEFAULT_CELLS } from "./commands/factory";
  import { updateField } from "./commands/fields";
  import { DEFAULT_DATE_FORMAT, type Field, type Place } from "./form";
  import type { Editor } from "./state.svelte";

  interface Props {
    editor: Editor;
    field: Field;
    place: Place;
    onclose: () => void;
  }

  let { editor, field, place, onclose }: Props = $props();

  const initial = untrack(() => String(field.default ?? ""));
  let draft = $state(initial);
  /** Removing a focused input may blur it once more */
  let done = false;
  const limit = $derived(field.type === "cells" ? (field.places[0]?.cells ?? DEFAULT_CELLS) : undefined);

  const valid = $derived(valuePasses(field, draft));

  function finish(keep: boolean): void {
    if (done) {
      return;
    }
    done = true;
    if (keep && draft !== initial) {
      editor.run(updateField(field.id, { default: draft }));
    }
    onclose();
  }

  function onkeydown(event: KeyboardEvent): void {
    if ((event.key === "Enter" && !event.isComposing) || event.key === "Escape") {
      event.preventDefault();
      event.stopPropagation(); // the field stays selected
      finish(event.key === "Enter");
    }
  }

  /** Lines of a pasted text become one line */
  function onpaste(event: ClipboardEvent & { currentTarget: HTMLInputElement }): void {
    const text = event.clipboardData?.getData("text/plain") ?? "";
    if (!/[\r\n]/.test(text)) {
      return;
    }
    event.preventDefault();
    const input = event.currentTarget;
    const [start, end] = [input.selectionStart ?? 0, input.selectionEnd ?? 0];
    const room = (limit ?? Infinity) - (input.value.length - (end - start));
    input.setRangeText(text.replace(/(\r\n|\r|\n)+/g, " ").slice(0, Math.max(room, 0)), start, end, "end");
    draft = input.value;
  }

  function focus(input: HTMLInputElement) {
    input.focus();
    if (input.type === "text") {
      input.setSelectionRange(input.value.length, input.value.length);
    }
  }
</script>

<div
  class="value"
  data-bar
  style:left="{place.x * 100}%"
  style:top="{place.y * 100}%"
  style:width="{place.w * 100}%"
  style:height="{place.h * 100}%"
>
  <input
    type={field.type === "date" ? "date" : "text"}
    inputmode={field.type === "number" ? "decimal" : undefined}
    maxlength={limit}
    placeholder={t("layout.valueHint")}
    aria-label={t("layout.defaultValue")}
    aria-invalid={!valid}
    style:font-size="max(12px, calc(var(--point, 1.3px) * {field.look.size || 10}))"
    style:color={field.look.color || null}
    style:text-align={field.look.align || null}
    bind:value={draft}
    {@attach focus}
    {onkeydown}
    {onpaste}
    onblur={() => finish(true)}
  />
  {#if field.type === "date" && !draft}
    <span class="note">{field.look.format || DEFAULT_DATE_FORMAT}</span>
  {/if}
  {#if !valid}
    <span class="note wrong" role="alert">{t("layout.problem.invalid_default")}</span>
  {/if}
</div>

<style>
  .value {
    position: absolute;
    z-index: 4;
  }
  input {
    box-sizing: border-box;
    width: 100%;
    height: 100%;
    min-height: 24px;
    padding: 0 2px;
    border: 2px solid var(--ink);
    border-radius: 3px;
    font-family: var(--font-text);
    color: var(--ink);
    background: var(--paper);
  }
  .note {
    display: block;
    width: max-content;
    padding: 0 4px;
    border-radius: 4px;
    font-size: 12px;
    color: var(--ink-2);
    background: var(--paper);
  }
  .wrong {
    font-weight: 600;
    color: var(--red);
  }
  /* A smaller text makes a phone zoom in */
  @media (pointer: coarse) {
    input {
      font-size: 16px !important;
    }
  }
</style>
