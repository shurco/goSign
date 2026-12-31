<script lang="ts" generics="T extends string">
  interface Props {
    options: readonly { value: T; label: string }[];
    value: T;
    /** What is chosen. Read aloud, not shown. */
    label: string;
    /** Segments in one frame for a setting, tags for a filter of a list */
    kind?: "segments" | "tags";
    disabled?: boolean;
  }

  let { options, value = $bindable(), label, kind = "segments", disabled = false }: Props = $props();

  const name = $props.id();
</script>

<fieldset class={kind} aria-label={label} {disabled}>
  {#each options as option (option.value)}
    <label>
      <input type="radio" {name} value={option.value} bind:group={value} />
      {option.label}
    </label>
  {/each}
</fieldset>

<style>
  fieldset {
    display: inline-flex;
    flex-wrap: wrap;
    box-sizing: border-box;
    min-width: 0;
    max-width: 100%;
    margin: 0;
    padding: 0;
    border: 0;
  }
  .segments {
    overflow: hidden;
    border: 2px solid var(--on-band);
    border-radius: 22px;
  }
  .tags {
    gap: 6px;
  }

  label {
    position: relative;
    display: flex;
    align-items: center;
    min-height: 40px;
    padding: 0 16px;
    font: 800 21px/1 var(--font-display);
    color: var(--on-band);
    cursor: pointer;
  }
  .tags label {
    min-height: 44px;
    border-radius: 22px;
  }
  label:has(:checked) {
    color: var(--on-band-flip);
    background: var(--on-band);
  }
  label:has(:focus-visible) {
    outline: 3px solid var(--on-band);
    outline-offset: 2px;
  }
  /* The frame cuts what is outside of it */
  .segments label:has(:focus-visible) {
    outline-color: currentColor;
    outline-offset: -6px;
  }
  fieldset:disabled label {
    opacity: 0.5;
    cursor: default;
  }

  /* The label is the button, the radio stays for the keyboard and for reading aloud */
  input {
    position: absolute;
    inset: 0;
    margin: 0;
    opacity: 0;
    cursor: inherit;
  }
</style>
