<script lang="ts">
  import { getLocale, t } from "@/i18n/index.svelte";
  import { inkParts, type InkStep } from "./ink";

  interface Props {
    steps: InkStep[];
    size: "row" | "band" | "hero";
    /** Names under the line. By default everywhere except in a row. */
    names?: boolean;
    /** Index of the step that is being drawn now */
    fresh?: number;
    /** Index of the step whose name stands out, besides the ones that are next */
    current?: number;
    /** Text for a screen reader instead of the default one about signatures, "" for a decoration */
    label?: string;
  }

  let { steps, size, names = size !== "row", fresh, current, label }: Props = $props();

  const SIZES = {
    row: { height: 34, stroke: 2.6 },
    band: { height: 66, stroke: 5 },
    hero: { height: 104, stroke: 7 }
  };
  const MOST_NAMES = 7;

  let width = $state(0);

  const { height, stroke } = $derived(SIZES[size]);
  const parts = $derived(width ? inkParts(steps, width, height, stroke) : []);
  const done = $derived(steps.filter((step) => step.state === "done").length);
  const tooMany = $derived(steps.length > MOST_NAMES);
  const withNames = $derived(names && !tooMany);

  const nameOf = (step: InkStep): string => step.label.trim() || t("ui.noName");

  /** "Next: Anna and Mira", or nothing if no step has the state */
  function sentence(key: string, state: InkStep["state"]): string[] {
    const found = steps.filter((step) => step.state === state).map(nameOf);
    return found.length ? [t(key, { names: new Intl.ListFormat(getLocale()).format(found) })] : [];
  }

  const description = $derived(
    label ??
      [
        t("ui.lineProgress", { done, total: steps.length }),
        ...sentence("ui.lineSigned", "done"),
        ...sentence("ui.lineDeclined", "declined"),
        ...sentence("ui.lineNext", "next")
      ].join(". ")
  );

  // The words around a decoration say what it shows
  const caption = $derived(
    label === ""
      ? ""
      : [
          ...(tooMany ? [t("ui.lineCount", { done, total: steps.length })] : []),
          ...(!withNames && steps.some((step) => step.state === "declined") ? [t("ui.declined")] : [])
        ].join(". ")
  );
</script>

<div
  class="ink"
  role={description ? "img" : undefined}
  aria-label={description || undefined}
  aria-hidden={description ? undefined : "true"}
  bind:clientWidth={width}
>
  {#key fresh}
    <svg {height} stroke-width={stroke}>
      {#each parts as part, i (i)}
        <path
          d={part.d}
          class={{ fresh: i === fresh && !part.dotted }}
          pathLength={i === fresh && !part.dotted ? 1 : undefined}
          stroke-dasharray={part.dotted ? `1 ${stroke * 2.6}` : undefined}
        />
      {/each}
    </svg>
  {/key}

  {#if withNames}
    <div class="names" style:--steps={steps.length}>
      {#each steps as step, i (i)}
        <span class={["name", { next: step.state === "next" || i === current }]}>
          {nameOf(step)}
          {#if step.state === "declined"}
            <span class="word">{t("ui.declined")}</span>
          {/if}
        </span>
      {/each}
    </div>
  {/if}
  {#if caption}
    <div class="caption">{caption}</div>
  {/if}
</div>

<style>
  .ink {
    width: 100%;
    min-width: 0;
  }

  svg {
    display: block;
    width: 100%;
    overflow: visible;
    fill: none;
    stroke: currentColor;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .fresh {
    stroke-dasharray: 1;
    animation: draw 1.1s cubic-bezier(0.5, 0, 0.2, 1) both;
  }
  @keyframes draw {
    from {
      stroke-dashoffset: 1;
    }
    to {
      stroke-dashoffset: 0;
    }
  }

  .names {
    display: grid;
    grid-template-columns: repeat(var(--steps), minmax(0, 1fr));
    margin-top: 6px;
  }
  .name {
    padding: 0 4px 0 16%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font: 600 21px/1.15 var(--font-display);
  }
  .next {
    font-weight: 800;
  }
  .word {
    display: block;
  }
  .caption {
    margin-top: 2px;
    font: 600 14px/1.15 var(--font-text);
  }
</style>
