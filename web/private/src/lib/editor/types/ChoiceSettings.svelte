<!-- A checkbox and the fields with options -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import Choice from "@/ui/Choice.svelte";
  import Field from "@/ui/Field.svelte";
  import { placeAsList, placePerOption } from "../commands/places";
  import type { Field as FormField } from "../form";
  import type { Screen } from "../screen.svelte";
  import type { Editor } from "../state.svelte";
  import OptionList from "./OptionList.svelte";
  import { patch } from "./patch";
  import Toggle from "./Toggle.svelte";

  interface Props {
    editor: Editor;
    screen: Screen;
    field: FormField;
    ratio: number;
  }

  let { editor, screen, field, ratio }: Props = $props();

  const perOption = $derived(field.places.some((place) => place.option_id));
  const chosen = $derived(typeof field.default === "string" ? field.default : "");
</script>

{#if field.type === "checkbox"}
  <Toggle
    label={t("layout.ticked")}
    checked={field.default === true}
    onchange={(on) => patch(editor, field, { default: on })}
  />
{:else}
  {#if field.type !== "select"}
    <Choice
      label={t("layout.arrange.label")}
      options={[
        { value: "list", label: t("layout.arrange.list") },
        { value: "each", label: t("layout.arrange.each") }
      ]}
      bind:value={
        () => (perOption ? "each" : "list"),
        (value) => editor.run((value === "each" ? placePerOption : placeAsList)(field.id, ratio))
      }
    />
  {/if}
  <OptionList {editor} {screen} {field} {perOption} {ratio} />
  {#if field.type !== "multiple"}
    <Field
      label={t("layout.chosen")}
      type="select"
      options={[
        { value: "", label: t("layout.nothingChosen") },
        ...field.options.filter((o) => o.label).map((o) => ({ value: o.label, label: o.label }))
      ]}
      bind:value={() => chosen, (value) => patch(editor, field, { default: value })}
    />
  {/if}
{/if}
