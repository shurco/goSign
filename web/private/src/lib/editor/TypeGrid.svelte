<!-- The 14 types: a press chooses one for the next click on a page, a drag puts it there at once -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import Icon from "@/ui/Icon.svelte";
  import { FIELD_TYPES, TYPE_DATA } from "./form";
  import type { Placing } from "./placing";
  import type { Screen } from "./screen.svelte";
  import { TYPE_ICONS, TYPE_KEYS } from "./types/icons";

  let { screen, placing }: { screen: Screen; placing: Placing } = $props();
</script>

<div class="types" data-types role="group" aria-label={t("layout.fieldTypes")}>
  {#each FIELD_TYPES as type (type)}
    <button
      type="button"
      draggable="true"
      aria-pressed={screen.armed === type}
      aria-keyshortcuts={TYPE_KEYS[type]}
      onclick={() => (screen.armed = screen.armed === type ? null : type)}
      ondragstart={(event) => event.dataTransfer?.setData(TYPE_DATA, type)}
    >
      <Icon name={TYPE_ICONS[type]} size={20} />
      {t(`layout.types.${type}`)}
      {#if TYPE_KEYS[type]}<kbd aria-hidden="true">{TYPE_KEYS[type]}</kbd>{/if}
    </button>
  {/each}
</div>
<button type="button" class="unplaced" onclick={() => placing.unplaced("file")}>{t("layout.fileWithoutPlace")}</button>

<style>
  .types {
    display: grid;
    flex: none;
    grid-template-columns: repeat(3, 1fr);
    gap: 4px;
    padding: 10px 10px 4px;
    border-top: 2px solid color-mix(in srgb, var(--ink) 15%, transparent);
  }
  .types button {
    position: relative;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 2px;
    min-width: 0;
    min-height: 48px;
    padding: 4px 2px;
    border: 0;
    border-radius: 10px;
    font: 800 17px/1 var(--font-display);
    color: var(--ink);
    background: var(--paper);
    overflow-wrap: anywhere;
    cursor: pointer;
  }
  .types button[aria-pressed="true"] {
    color: var(--paper);
    background: var(--red);
  }
  kbd {
    position: absolute;
    top: 3px;
    right: 6px;
    font: 600 10px var(--font-text);
    opacity: 0.6;
  }
  .unplaced {
    align-self: center;
    min-height: 36px;
    border: 0;
    font: 600 13px var(--font-text);
    color: var(--ink);
    background: none;
    text-decoration: underline;
    cursor: pointer;
  }
  /* A phone: one row that scrolls sideways, the last type in sight is cut and shows that there is more */
  @media (max-width: 767.98px) {
    .types {
      display: flex;
      overflow-x: auto;
      padding: 6px 8px;
      background: var(--line);
    }
    .types button {
      flex: 0 0 74px;
      min-height: 52px;
    }
    /* No keys on a phone, and the bar of a chosen type offers a file without a place */
    kbd,
    .unplaced {
      display: none;
    }
  }
</style>
