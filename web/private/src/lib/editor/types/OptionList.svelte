<!-- The options of a field: several lines pasted into one become several options -->
<script lang="ts">
  import { tick } from "svelte";
  import { t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";
  import Icon from "@/ui/Icon.svelte";
  import { addOptions, moveOption, removeOption, renameOption } from "../commands/options";
  import { addPlaces } from "../commands/places";
  import type { Field, Option } from "../form";
  import { centered, defaultSize } from "../geometry";
  import type { Screen } from "../screen.svelte";
  import type { Editor } from "../state.svelte";

  interface Props {
    editor: Editor;
    screen: Screen;
    field: Field;
    /** Every option has a place of its own on the pages */
    perOption: boolean;
    ratio: number;
  }

  let { editor, screen, field, perOption, ratio }: Props = $props();

  let list = $state<HTMLElement>();
  const labels = $derived(field.options.map((option) => option.label));

  const isRepeated = (option: Option) =>
    option.label !== "" && labels.indexOf(option.label) !== labels.lastIndexOf(option.label);
  const isPlaced = (option: Option) => field.places.some((place) => place.option_id === option.id);

  async function add(after?: string): Promise<void> {
    editor.run(addOptions(field.id, [""], after));
    await tick();
    const inputs = list!.querySelectorAll("input");
    inputs[after ? field.options.findIndex((o) => o.id === after) + 1 : inputs.length - 1]?.focus();
  }

  function paste(event: ClipboardEvent, option: Option): void {
    const [first, ...rest] = (event.clipboardData?.getData("text") ?? "").split(/\r?\n/).filter((line) => line.trim());
    if (rest.length) {
      event.preventDefault();
      editor.run(renameOption(field.id, option.id, first.trim()), { merge: { key: "paste" } });
      editor.run(
        addOptions(
          field.id,
          rest.map((line) => line.trim()),
          option.id
        ),
        { merge: { key: "paste" } }
      );
      editor.seal();
    }
  }

  function showPlace(option: Option): void {
    const index = field.places.findIndex((place) => place.option_id === option.id);
    if (index >= 0) {
      editor.select([field.id]);
      editor.show({ fieldId: field.id });
      return;
    }
    const size = defaultSize("checkbox", ratio);
    const page_id = screen.currentPage || editor.form.pages[0].id;
    editor.run(addPlaces(field.id, [{ page_id, ...centered({ x: 0.5, y: 0.5 }, size), option_id: option.id }]));
  }
</script>

<fieldset bind:this={list}>
  <legend>{t("layout.optionsTitle")}</legend>
  {#each field.options as option, index (option.id)}
    <div class="row">
      <input
        aria-label={t("layout.option", { number: index + 1 })}
        aria-invalid={!option.label || isRepeated(option)}
        value={option.label}
        onchange={(event) => editor.run(renameOption(field.id, option.id, event.currentTarget.value))}
        onpaste={(event) => paste(event, option)}
        onkeydown={(event) => {
          if (event.key === "Enter") {
            event.currentTarget.blur();
            void add(option.id);
          }
        }}
      />
      <button
        type="button"
        aria-label={t("layout.optionUp", { number: index + 1 })}
        disabled={index === 0}
        onclick={() => editor.run(moveOption(field.id, option.id, -1))}
      >
        <Icon name="chevron-up" size={16} />
      </button>
      <button
        type="button"
        aria-label={t("layout.optionDown", { number: index + 1 })}
        disabled={index === field.options.length - 1}
        onclick={() => editor.run(moveOption(field.id, option.id, 1))}
      >
        <Icon name="chevron-down" size={16} />
      </button>
      <button
        type="button"
        aria-label={t("layout.removeOption", { number: index + 1 })}
        disabled={field.options.length < 2}
        onclick={() => editor.run(removeOption(field.id, option.id))}
      >
        <Icon name="x" size={16} />
      </button>
    </div>
    {#if !option.label}
      <p class="mark">{t("layout.optionEmpty")}</p>
    {:else if isRepeated(option)}
      <p class="mark">{t("layout.optionRepeated")}</p>
    {/if}
    {#if perOption}
      <div class="place">
        {#if !isPlaced(option)}<span class="mark">{t("layout.optionNoPlace")}</span>{/if}
        <Button kind="link" onclick={() => showPlace(option)}>
          {t(isPlaced(option) ? "layout.showPlace" : "layout.addPlace")}
        </Button>
      </div>
    {/if}
  {/each}
  <Button kind="small" onclick={() => add()}>{t("layout.addOption")}</Button>
</fieldset>

<style>
  fieldset {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 4px;
    margin: 0;
    padding: 0;
    border: 0;
  }
  .row {
    display: flex;
    width: 100%;
  }
  input {
    flex: 1;
    min-width: 0;
    min-height: 36px;
    border: 1px solid var(--field-border);
    border-radius: 8px;
    padding-inline: 8px;
    font: inherit;
  }
  input[aria-invalid="true"] {
    border-color: var(--red);
  }
  .row button {
    display: grid;
    place-items: center;
    width: 28px;
    border: 0;
    background: none;
    cursor: pointer;
  }
  .row button:disabled {
    opacity: 0.35;
  }
  .mark {
    margin: 0;
    font-weight: 600;
    color: var(--red);
  }
  .place {
    display: flex;
    gap: 10px;
    align-items: center;
  }
</style>
