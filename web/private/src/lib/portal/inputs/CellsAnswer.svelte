<!-- One input drawn as cells, so that pasting works. -->
<script lang="ts">
  import type { Field } from "@/editor/form";
  import { keyboardFor } from "./keyboard";

  let { field, label, value, onvalue }: { field: Field; label: string; value: unknown; onvalue: (v: string) => void } =
    $props();

  const cells = $derived(field.places[0]?.cells ?? 1);
  const text = $derived(String(value ?? ""));
  const keyboard = $derived(keyboardFor(field));

  function type(event: Event & { currentTarget: HTMLInputElement }): void {
    const input = event.currentTarget;
    // Pasted numbers often come in groups
    const typed = input.value.length > cells ? input.value.replace(/\s/g, "") : input.value;
    input.value = typed.slice(0, cells);
    onvalue(input.value);
  }
</script>

<div class="cells" style:--cells={cells}>
  <input aria-label={label} autocomplete="off" inputmode={keyboard.inputmode} value={text} oninput={type} />
  {#each { length: cells } as _, i (i)}
    <span class={{ next: i === text.length }} aria-hidden="true">{text[i] ?? ""}</span>
  {/each}
</div>

<style>
  .cells {
    position: relative;
    display: grid;
    grid-template-columns: repeat(var(--cells), minmax(0, 1fr));
    gap: 4px;
  }
  input {
    position: absolute;
    inset: 0;
    width: 100%;
    border: 0;
    font-size: 16px;
    opacity: 0;
  }
  span {
    min-height: 48px;
    border-bottom: 5px solid var(--on-band);
    font: 800 30px/48px var(--font-display);
    text-align: center;
  }
  input:focus-visible ~ .next {
    background: color-mix(in srgb, var(--on-band) 25%, transparent);
  }
</style>
