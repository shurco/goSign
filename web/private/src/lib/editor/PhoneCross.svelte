<!-- The cross of the selected field on a phone, which has no bar over the field -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import Icon from "@/ui/Icon.svelte";
  import { placeToRemove, removeSelected } from "./actions";
  import type { Place } from "./form";
  import type { Screen } from "./screen.svelte";
  import type { Editor } from "./state.svelte";

  let { editor, screen, place }: { editor: Editor; screen: Screen; place: Place } = $props();

  // Above the field, away from the handle of the size. Near the top of the page there is no room.
  const below = $derived(place.y < 0.13);
</script>

<button
  type="button"
  class={["cross", { below }]}
  data-tone="ink"
  aria-label={placeToRemove(editor, screen) ? t("layout.removeThisPlace") : t("common.delete")}
  style:left="{(place.x + place.w) * 100}%"
  style:top="{(below ? place.y + place.h : place.y) * 100}%"
  onclick={() => removeSelected(editor, screen)}
>
  <Icon name="x" size={18} />
</button>

<style>
  .cross {
    position: absolute;
    z-index: 3;
    display: grid;
    place-items: center;
    width: 44px;
    height: 44px;
    padding: 0;
    border: 0;
    border-radius: 50%;
    color: var(--text);
    background: var(--band);
    transform: translate(-100%, calc(-100% - 20px));
    cursor: pointer;
  }
  .below {
    transform: translate(-100%, 28px);
  }
</style>
