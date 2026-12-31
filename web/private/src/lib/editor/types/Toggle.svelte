<script lang="ts">
  interface Props {
    label: string;
    checked: boolean;
    disabled?: boolean;
    onchange: (checked: boolean) => void;
  }

  let { label, checked, disabled = false, onchange }: Props = $props();
</script>

<label>
  <input
    type="checkbox"
    role="switch"
    {checked}
    {disabled}
    onchange={(event) => onchange(event.currentTarget.checked)}
  />
  {label}
</label>

<style>
  label {
    display: flex;
    align-items: center;
    gap: 8px;
    min-height: 32px;
    cursor: pointer;
  }
  input {
    flex: none;
    width: 18px;
    height: 18px;
    margin: 0;
    accent-color: var(--ink);
  }
  @media (pointer: coarse) {
    label {
      min-height: 44px;
    }
  }
</style>
