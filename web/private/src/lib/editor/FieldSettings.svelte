<!-- The settings of one field. Every change applies at once. -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import FieldInput from "@/ui/Field.svelte";
  import CommonSettings from "./CommonSettings.svelte";
  import { hasTextLook } from "./commands/factory";
  import { hasOptions, type Field } from "./form";
  import { displayName, NAME_LIMIT } from "./naming";
  import { problemsOf } from "./problems";
  import RuleForm from "./RuleForm.svelte";
  import type { Screen } from "./screen.svelte";
  import SettingsPanel from "./SettingsPanel.svelte";
  import type { Editor } from "./state.svelte";
  import ChoiceSettings from "./types/ChoiceSettings.svelte";
  import HintSettings from "./types/HintSettings.svelte";
  import { TYPE_ICONS } from "./types/icons";
  import LookSettings from "./types/LookSettings.svelte";
  import OtherSettings from "./types/OtherSettings.svelte";
  import { patch } from "./types/patch";
  import PlaceSettings from "./types/PlaceSettings.svelte";
  import SignatureSettings from "./types/SignatureSettings.svelte";
  import TextSettings from "./types/TextSettings.svelte";

  interface Props {
    editor: Editor;
    screen: Screen;
    field: Field;
    /** Height over width of the current page */
    ratio: number;
  }

  let { editor, screen, field, ratio }: Props = $props();

  type View = "look" | "rules" | "hint" | "places";
  let view = $state<View | null>(null);

  const views = $derived<View[]>(
    hasTextLook(field.type) ? ["look", "rules", "hint", "places"] : ["rules", "hint", "places"]
  );
  const name = $derived(displayName(field, editor.form));
  const problems = $derived(problemsOf(field));
</script>

<SettingsPanel
  title={view ? t(`layout.view.${view}`) : name}
  icon={TYPE_ICONS[field.type]}
  anchor={field.id}
  onback={view ? () => (view = null) : undefined}
  onclose={() => (screen.settings = null)}
>
  {#if view === "look"}
    <LookSettings {editor} {field} />
  {:else if view === "rules"}
    <RuleForm {editor} {field} ontry={() => (screen.trying = true)} />
  {:else if view === "hint"}
    <HintSettings {editor} {field} />
  {:else if view === "places"}
    <PlaceSettings {editor} {screen} {field} {ratio} />
  {:else}
    {#each problems as problem (problem)}
      <p class="problem" role="alert">{t(`layout.problem.${problem}`)}</p>
    {/each}
    <FieldInput
      label={t("layout.fieldName")}
      hint={t("layout.nameSeen")}
      placeholder={name}
      maxlength={NAME_LIMIT}
      onblur={editor.seal}
      bind:value={() => field.name, (value) => patch(editor, field, { name: value }, "name")}
    />
    {#if screen.narrow}
      <!-- A phone checks names, signers and order, the rest is set on a computer -->
    {:else if ["text", "number", "date", "cells"].includes(field.type)}
      <TextSettings {editor} {field} />
    {:else if hasOptions(field.type) || field.type === "checkbox"}
      <ChoiceSettings {editor} {screen} {field} {ratio} />
    {:else if ["signature", "initials", "stamp"].includes(field.type)}
      <SignatureSettings {editor} {field} />
    {:else}
      <OtherSettings {field} />
    {/if}
    <CommonSettings {editor} {screen} {field} />
    <nav hidden={screen.narrow}>
      {#each views as item (item)}
        <button type="button" onclick={() => (view = item)}>
          <span>{t(`layout.view.${item}`)}</span>
          <span>{item === "places" ? field.places.length : ""} ›</span>
        </button>
      {/each}
    </nav>
  {/if}
</SettingsPanel>

<style>
  .problem {
    margin: 0;
    font-weight: 600;
    color: var(--red);
  }
  nav button {
    display: flex;
    justify-content: space-between;
    width: 100%;
    min-height: 40px;
    border: 0;
    border-top: 1px solid var(--line);
    font: 700 14px var(--font-text);
    background: none;
    cursor: pointer;
  }
</style>
