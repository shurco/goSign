<!-- The header: the name of the template, saving, undo, zoom and the way on -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";
  import Icon from "@/ui/Icon.svelte";
  import type { Autosave } from "./autosave.svelte";
  import { updateTitle } from "./commands/title";
  import type { Screen } from "./screen.svelte";
  import type { Editor } from "./state.svelte";
  import SaveButton from "./SaveButton.svelte";
  import SaveStatus from "./SaveStatus.svelte";
  import ZoomControl from "./ZoomControl.svelte";

  interface Props {
    editor: Editor;
    screen: Screen;
    templateId: string;
    autosave: Autosave;
    onsend: () => void;
  }

  let { editor, screen, templateId, autosave, onsend }: Props = $props();
</script>

<header class="bar" data-tone="red">
  <a class="back" href="/templates" aria-label={t("common.back")}><Icon name="arrow-left" size={22} /></a>
  <input
    class="name"
    aria-label={t("layout.templateName")}
    value={editor.form.title}
    maxlength="255"
    oninput={(event) => editor.run(updateTitle(event.currentTarget.value), { merge: { key: "title" } })}
    onblur={() => editor.seal()}
  />
  <SaveStatus {autosave} form={editor.form} />
  <SaveButton {autosave} />
  <span class="steps">
    <button type="button" aria-label={t("layout.undo")} disabled={!editor.canUndo} onclick={editor.undo}>
      <Icon name="arrow-back-up" size={20} />
    </button>
    <button type="button" aria-label={t("layout.redo")} disabled={!editor.canRedo} onclick={editor.redo}>
      <Icon name="arrow-forward-up" size={20} />
    </button>
  </span>
  <span class="wide"><ZoomControl {screen} /></span>
  <!-- The place of "Find fields" is here once the server can look for them -->
  <span class="wide">
    <Button kind="small" href="/templates/{templateId}/view" target="_blank">{t("layout.preview")}</Button>
  </span>
  <!-- A narrow window has this button under the header, with what it cannot do -->
  <span class="wide"><Button onclick={onsend}>{t("shell.send")}</Button></span>
</header>

<style>
  .bar {
    display: flex;
    flex: none;
    align-items: center;
    flex-wrap: wrap;
    gap: 12px;
    padding: 6px 14px;
    color: var(--text);
    background: var(--band);
  }
  .back,
  .steps button {
    display: grid;
    flex: none;
    place-items: center;
    width: 44px;
    height: 44px;
    color: inherit;
  }
  .steps {
    display: flex;
  }
  .steps button {
    border: 0;
    background: none;
    cursor: pointer;
  }
  .steps button:disabled {
    opacity: 0.45;
    cursor: default;
  }
  .name {
    flex: 1 1 8em;
    min-width: 0;
    border: 2px solid transparent;
    border-radius: 8px;
    font: 800 28px/1.1 var(--font-display);
    color: inherit;
    background: transparent;
    text-overflow: ellipsis;
  }
  .name:hover,
  .name:focus {
    border-color: var(--on-band);
  }
  @media (max-width: 767.98px) {
    .wide {
      display: none;
    }
    .name {
      font-size: 22px;
    }
  }
</style>
