<!-- The pointer over the pages: placing, moving and resizing -->
<script lang="ts">
  import type { Snippet } from "svelte";
  import { t } from "@/i18n/index.svelte";
  import { canBeUnplaced } from "./commands/factory";
  import { TYPE_DATA, type FieldType } from "./form";
  import { pageElement, startPress, targetOf, type Context, type Press } from "./pointer";

  let { context, children }: { context: Context; children: Snippet } = $props();

  const screen = $derived(context.screen);
  let press: Press | null = null;
  let pointerId = 0;
  /** The last press was on a field. With a captured pointer a double click has no such target. */
  let onField = false;

  /** Ends a press without a change: the field is where it was before the move. */
  function abort(): void {
    press = null;
    screen.preview = null;
    screen.frame = null;
  }

  function onpointerdown(event: PointerEvent & { currentTarget: HTMLElement }): void {
    if (event.button !== 0 || !event.isPrimary) {
      return;
    }
    context.values.cancel();
    onField = !!(event.target as Element).closest("[data-field]");
    press = startPress(context, event);
    pointerId = event.pointerId;
    if (press && event.pointerType !== "touch") {
      event.preventDefault();
      // The focus would stay in a text input, and keys would not reach the fields
      (document.activeElement as HTMLElement | null)?.blur();
      (event.target as Element).closest<HTMLElement>("[data-field]")?.focus({ preventScroll: true });
    }
    if (press) {
      event.currentTarget.setPointerCapture?.(event.pointerId);
    }
  }

  function onpointerup(event: PointerEvent): void {
    if (event.pointerId === pointerId) {
      press?.end(event);
      abort();
    }
  }

  // A finger scrolls the pages, a pen of a tablet draws like a mouse
  function pen(node: HTMLElement) {
    const hold = (event: TouchEvent) => {
      if ([...event.touches].some((touch) => (touch as Touch & { touchType?: string }).touchType === "stylus")) {
        event.preventDefault();
      }
    };
    node.addEventListener("touchmove", hold, { passive: false });
    return () => node.removeEventListener("touchmove", hold);
  }

  function ondrop(event: DragEvent): void {
    const type = event.dataTransfer?.getData(TYPE_DATA) as FieldType | "" | undefined;
    const page = pageElement(event.target);
    if (!type || !page) {
      return;
    }
    event.preventDefault();
    const box = page.getBoundingClientRect();
    const point = { x: (event.clientX - box.left) / box.width, y: (event.clientY - box.top) / box.height };
    context.placing.drop(type, targetOf(context, page), point);
  }
</script>

<svelte:window onblur={abort} />

<div
  class={["placement", { armed: screen.armed }]}
  role="presentation"
  {@attach pen}
  {onpointerdown}
  onpointermove={(event) => event.pointerId === pointerId && press?.move(event)}
  {onpointerup}
  onpointercancel={abort}
  onlostpointercapture={abort}
  onclick={(event) => {
    const box = (event.target as Element).closest<HTMLElement>("[data-field]");
    // A click without a press comes from a screen reader, on a phone it opens the field too
    if (screen.narrow && !event.detail && box) {
      context.editor.select([box.dataset.field!]);
      screen.settings = box.dataset.field!;
    }
    context.values.click();
  }}
  ondblclick={() => {
    context.values.cancel();
    if (onField) {
      screen.nameFocus++;
    }
  }}
  onfocusin={(event) => {
    const box = (event.target as Element).closest<HTMLElement>("[data-field]");
    // Only from the keyboard: a press of the pointer selects by itself
    if (!box?.matches(":focus-visible")) {
      return;
    }
    screen.pressed = { fieldId: box.dataset.field!, index: Number(box.dataset.place) };
    if (!context.editor.selection.includes(box.dataset.field!)) {
      context.editor.select([box.dataset.field!]);
    }
  }}
  ondragover={(event) => event.dataTransfer?.types.includes(TYPE_DATA) && event.preventDefault()}
  {ondrop}
>
  {@render children()}
</div>

{#if screen.armed}
  <div class="hint" data-tone="ink" role="status">
    <span>
      {t(screen.narrow ? "layout.armedPhone" : "layout.armed", { type: t(`layout.types.${screen.armed}`) })}
    </span>
    {#if !screen.armedField && canBeUnplaced(screen.armed)}
      <button type="button" onclick={() => context.placing.unplaced(screen.armed!)}>{t("layout.addUnplaced")}</button>
    {/if}
    <button type="button" onclick={() => (screen.armed = null)}>{t("common.cancel")}</button>
  </div>
{/if}

<style>
  .placement {
    display: flex;
    flex-direction: column;
    gap: 14px;
  }
  .armed :global([data-page]) {
    cursor: crosshair;
  }
  .hint {
    position: fixed;
    bottom: 20px;
    left: 50%;
    z-index: 30;
    display: flex;
    align-items: center;
    gap: 14px;
    width: max-content;
    flex-wrap: wrap;
    max-width: calc(100vw - 24px);
    padding: 4px 10px 4px 20px;
    border-radius: 24px;
    transform: translateX(-50%);
    color: var(--text);
    background: var(--band);
  }
  button {
    min-height: 44px;
    border: 0;
    font: 700 15px var(--font-text);
    color: inherit;
    background: none;
    text-decoration: underline;
    cursor: pointer;
  }
</style>
