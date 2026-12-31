<!-- A setting that is on or off: the native checkbox, drawn as a switch. -->
<script lang="ts">
  let { checked = $bindable(), label }: { checked: boolean; label: string } = $props();
</script>

<label>
  <input type="checkbox" role="switch" aria-label={label} bind:checked />
</label>

<style>
  /* 44 px to press around a switch of 28 */
  label {
    display: inline-flex;
    flex: none;
    align-items: center;
    min-height: 44px;
    cursor: pointer;
  }
  input {
    position: relative;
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
