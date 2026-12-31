<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import Icon from "@/ui/Icon.svelte";
  import type { Screen } from "./screen.svelte";

  let { screen }: { screen: Screen } = $props();

  const steps = [50, 75, 100, 150, 200];
  const options = $derived(
    steps.includes(screen.percent) || screen.zoom === "fit" ? steps : [...steps, screen.percent].sort((a, b) => a - b)
  );
</script>

<div class="zoom" role="group" aria-label={t("layout.zoom.label")}>
  <button type="button" aria-label={t("layout.zoom.out")} onclick={() => screen.stepZoom(-1)}>
    <Icon name="minus" size={18} />
  </button>
  <select
    aria-label={t("layout.zoom.label")}
    value={String(screen.zoom)}
    onchange={(event) => {
      const value = event.currentTarget.value;
      screen.setZoom(value === "fit" ? value : Number(value));
    }}
  >
    <option value="fit">{t("layout.zoom.fit")}</option>
    {#each options as step (step)}
      <option value={String(step)}>{step} %</option>
    {/each}
  </select>
  <button type="button" aria-label={t("layout.zoom.in")} onclick={() => screen.stepZoom(1)}>
    <Icon name="plus" size={18} />
  </button>
</div>

<style>
  .zoom {
    display: flex;
    align-items: center;
    border-radius: 22px;
    background: color-mix(in srgb, var(--ink) 20%, transparent);
  }
  button {
    display: grid;
    place-items: center;
    width: 40px;
    height: 40px;
    border: 0;
    color: inherit;
    background: none;
    cursor: pointer;
  }
  select {
    max-width: 9em;
    border: 0;
    font: 800 20px/1 var(--font-display);
    text-align: center;
    color: inherit;
    background: transparent;
    cursor: pointer;
  }
  option {
    color: var(--ink);
    background: var(--paper);
  }
</style>
