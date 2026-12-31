<!-- A large name that is written in place. `--name-size` sets its size. -->
<script lang="ts">
  import type { HTMLInputAttributes } from "svelte/elements";

  interface Props extends Omit<HTMLInputAttributes, "class" | "value"> {
    value: string;
    /** Read aloud, not shown */
    label: string;
  }

  let { value = $bindable(), label, ...rest }: Props = $props();
</script>

<input {...rest} aria-label={label} maxlength="255" autocomplete="off" bind:value />

<style>
  input {
    box-sizing: border-box;
    flex: 1;
    min-width: 0;
    width: 100%;
    margin: 0;
    padding: 0;
    border: 0;
    border-bottom: 4px solid transparent;
    border-radius: 0;
    font: 800 var(--name-size, 56px) / 1.1 var(--font-display);
    text-overflow: ellipsis;
    color: inherit;
    background: none;
  }
  input:not(:read-only):hover {
    border-bottom-color: var(--line);
  }
  input:not(:read-only):focus {
    border-bottom-color: var(--on-band);
  }
  input::placeholder {
    color: var(--text-2);
    opacity: 0.6;
  }
</style>
