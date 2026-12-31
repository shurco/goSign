<!-- Text, number, date and cells: the value of the author, its format and its check -->
<script lang="ts">
  import { d, t } from "@/i18n/index.svelte";
  import Field from "@/ui/Field.svelte";
  import { CELL_LIMIT, setCells } from "../commands/places";
  import { DEFAULT_DATE_FORMAT, SIGNING_DATE, type Field as FormField } from "../form";
  import type { Editor } from "../state.svelte";
  import CheckSettings from "./CheckSettings.svelte";
  import { patch, patchLook, toNumber } from "./patch";
  import Toggle from "./Toggle.svelte";

  let { editor, field }: { editor: Editor; field: FormField } = $props();

  // The formats that the server prints, see pkg/pdf/overlay/format.go. Names of months are English there.
  const NUMBER_FORMATS = ["", "comma", "dot", "space", "usd", "eur", "gbp", "percent"];
  const DATE_FORMATS = [
    "DD.MM.YYYY",
    "DD/MM/YYYY",
    "DD-MM-YYYY",
    "MM/DD/YYYY",
    "YYYY-MM-DD",
    "D MMM YYYY",
    "D MMMM YYYY",
    "MMM D, YYYY",
    "MMMM D, YYYY",
    "MMMM YYYY"
  ];

  const signing = $derived(field.default === SIGNING_DATE);
  const value = $derived(signing ? "" : String(field.default ?? ""));
  const cells = $derived(field.places[0]?.cells ?? 0);
  const setDefault = (text: string) => patch(editor, field, { default: text }, "default");

  function typeCells(text: string): void {
    const count = Math.round(toNumber(text) ?? 0);
    if (count >= 1 && count <= CELL_LIMIT) {
      editor.run(setCells(field.id, count), { merge: { key: `cells:${field.id}` } });
    }
  }
</script>

{#if field.type === "cells"}
  <Field
    label={t("layout.cellCount")}
    type="number"
    min="1"
    max={String(CELL_LIMIT)}
    onblur={editor.seal}
    bind:value={() => String(cells || ""), typeCells}
  />
{/if}
{#if field.type === "date"}
  <Field
    label={t("layout.format")}
    type="select"
    options={DATE_FORMATS.map((format) => ({ value: format, label: format }))}
    bind:value={() => field.look.format || DEFAULT_DATE_FORMAT, (format) => patchLook(editor, field, { format })}
  />
  <p class="note">{d(new Date())}</p>
  <Toggle
    label={t("layout.signingDate")}
    checked={signing}
    onchange={(on) => patch(editor, field, { default: on ? SIGNING_DATE : "" })}
  />
  {#if !signing}
    <Field label={t("layout.defaultValue")} type="date" onblur={editor.seal} bind:value={() => value, setDefault} />
  {/if}
{:else}
  <Field label={t("layout.defaultValue")} onblur={editor.seal} bind:value={() => value, setDefault} />
{/if}
{#if field.type === "number"}
  <Field
    label={t("layout.format")}
    type="select"
    options={NUMBER_FORMATS.map((format) => ({ value: format, label: t(`layout.number.${format || "plain"}`) }))}
    bind:value={() => field.look.format, (format) => patchLook(editor, field, { format })}
  />
  <div class="pair">
    {#each ["min", "max", "step"] as const as limit (limit)}
      <Field
        label={t(`layout.check.${limit}`)}
        type="number"
        step="any"
        onblur={editor.seal}
        bind:value={
          () => String(field.check[limit] ?? ""),
          (text) => patch(editor, field, { check: { ...field.check, [limit]: toNumber(text) } }, limit)
        }
      />
    {/each}
  </div>
{:else if field.type !== "date"}
  <CheckSettings {editor} {field} />
{/if}

<style>
  .pair {
    display: flex;
    gap: 8px;
  }
  .note {
    margin: 0;
    color: var(--ink-2);
  }
</style>
