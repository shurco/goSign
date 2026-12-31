<!-- A setting that is on or off: the native checkbox, drawn as a switch. -->
<script lang="ts">
  interface Props {
    checked: boolean;
    label: string;
    /** Writes the label next to the switch */
    visible?: boolean;
  }

  let { checked = $bindable(), label, visible = false }: Props = $props();
</script>

<label>
  <input type="checkbox" role="switch" aria-label={label} bind:checked />
  {#if visible}
    {label}
  {/if}
</label>

<style>
  /* 44 px to press around a switch of 28 */
  label {
    display: inline-flex;
    flex: none;
    align-items: center;
    gap: 10px;
    min-height: 44px;
    font-weight: 600;
    cursor: pointer;
  }
  input {
    position: relative;
    flex: none;
    width: 48px;
    height: 28px;
    margin: 0;
    appearance: none;
    border: 2px solid var(--ink);
    border-radius: 14px;
    background: var(--paper);
    cursor: pointer;
  }
  input::after {
    content: "";
    position: absolute;
    top: 3px;
    left: 3px;
    width: 18px;
    height: 18px;
    border-radius: 50%;
    background: var(--ink);
    transition: translate 0.15s;
  }
  input:checked {
    background: var(--mint);
  }
  input:checked::after {
    translate: 20px;
  }
</style>
