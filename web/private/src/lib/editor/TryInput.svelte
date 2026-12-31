<!-- An answer to try for one field -->
<script lang="ts">
  import FieldInput from "@/ui/Field.svelte";
  import { hasOptions, type Field, type Form } from "./form";
  import { displayName } from "./naming";
  import Toggle from "./types/Toggle.svelte";

  let { form, field, value = $bindable() }: { form: Form; field: Field; value: unknown } = $props();

  const name = $derived(displayName(field, form));
  const chosen = $derived(Array.isArray(value) ? (value as string[]) : []);
  const filled = $derived(["signature", "initials", "stamp", "image", "file"].includes(field.type));
</script>

{#if field.type === "checkbox" || filled}
  <Toggle label={name} checked={!!value} onchange={(on) => (value = on)} />
{:else if field.type === "multiple"}
  <fieldset>
    <legend>{name}</legend>
    {#each field.options as option (option.id)}
      <Toggle
        label={option.label}
        checked={chosen.includes(option.label)}
        onchange={(on) => (value = on ? [...chosen, option.label] : chosen.filter((item) => item !== option.label))}
      />
    {/each}
  </fieldset>
{:else if hasOptions(field.type)}
  <FieldInput
    label={name}
    type="select"
    options={["", ...field.options.map((option) => option.label)].map((label) => ({ value: label, label }))}
    bind:value={() => String(value ?? ""), (next) => (value = next)}
  />
{:else}
  <FieldInput
    label={name}
    type={field.type === "date" ? "date" : "text"}
    bind:value={() => String(value ?? ""), (next) => (value = next)}
  />
{/if}

<style>
  fieldset {
    margin: 0;
    padding: 0;
    border: 0;
  }
</style>
