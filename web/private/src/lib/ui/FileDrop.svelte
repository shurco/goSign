<script lang="ts">
  interface Props {
    /** Filter of the file window, like ".pdf". A dropped file may have another type: check it in `onfile`. */
    accept: string;
    label: string;
    onfile: (file: File) => void;
    disabled?: boolean;
  }

  let { accept, label, onfile, disabled = false }: Props = $props();

  let over = $state(false);

  function take(event: Event & { currentTarget: HTMLInputElement }): void {
    const input = event.currentTarget;
    const file = input.files?.[0];
    input.value = ""; // so that the same file can be chosen again
    if (file) {
      onfile(file);
    }
  }
</script>

<label class={{ over, disabled }}>
  {label}
  <!-- The input covers the whole zone, so the browser itself takes a dropped file -->
  <input
    type="file"
    {accept}
    {disabled}
    onchange={take}
    ondragenter={() => (over = true)}
    ondragleave={() => (over = false)}
    ondrop={() => (over = false)}
  />
</label>

<style>
  label {
    position: relative;
    display: flex;
    align-items: center;
    justify-content: center;
    box-sizing: border-box;
    width: 100%;
    min-height: 96px;
    padding: 16px 20px;
    border: 4px dashed var(--on-band);
    border-radius: 20px;
    font: 800 30px/1 var(--font-display);
    text-align: center;
    overflow-wrap: anywhere;
    color: var(--on-band);
  }
  .over {
    color: var(--on-band-flip);
    background: var(--on-band);
  }
  .disabled {
    opacity: 0.5;
  }
  label:has(:focus-visible) {
    outline: 3px solid var(--on-band);
    outline-offset: 3px;
  }
  input {
    position: absolute;
    inset: 0;
    width: 100%;
    opacity: 0;
    cursor: pointer;
  }
  input:disabled {
    cursor: default;
  }
</style>
