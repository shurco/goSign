<!-- A tick box and the choices: large rows, a long list has a search. -->
<script lang="ts">
  import type { Field } from "@/editor/form";
  import { getLocale, t } from "@/i18n/index.svelte";
  import TextField from "@/ui/Field.svelte";

  let { field, label, value, onvalue }: { field: Field; label: string; value: unknown; onvalue: (v: unknown) => void } =
    $props();

  const LONG = 8;
  const id = $props.id();
  let search = $state("");

  const tick = $derived(field.type === "checkbox");
  const many = $derived(field.type === "multiple");
  const chosen = $derived(Array.isArray(value) ? (value as string[]) : []);
  const found = $derived(
    field.options.filter((option) =>
      option.label.toLocaleLowerCase(getLocale()).includes(search.trim().toLocaleLowerCase(getLocale()))
    )
  );

  function choose(option: string, checked: boolean): void {
    if (!many) {
      onvalue(option);
      return;
    }
    onvalue(checked ? [...chosen, option] : chosen.filter((other) => other !== option));
  }
</script>

{#if field.options.length > LONG}
  <TextField label={t("portal.choice.search")} type="search" bind:value={search} />
{/if}
<fieldset aria-label={label}>
  {#if tick}
    <label class="row">
      <input type="checkbox" checked={value === true} onchange={(e) => onvalue(e.currentTarget.checked)} />
      <span><strong>{t("portal.choice.agree")}</strong> {label}</span>
    </label>
  {:else}
    {#each found as option (option.id)}
      <label class="row">
        <input
          type={many ? "checkbox" : "radio"}
          name={id}
          checked={many ? chosen.includes(option.label) : value === option.label}
          onchange={(e) => choose(option.label, e.currentTarget.checked)}
        />
        <span>{option.label}</span>
      </label>
    {/each}
  {/if}
</fieldset>

<style>
  fieldset {
    min-width: 0;
    margin: 0;
    padding: 0;
    border: 0;
  }
  .row {
    display: flex;
    align-items: center;
    gap: 12px;
    min-height: 56px;
    border-bottom: 2px solid var(--on-band);
    font: 800 26px/1.1 var(--font-display);
    cursor: pointer;
  }
  input {
    flex: none;
    width: 24px;
    height: 24px;
    accent-color: var(--ink);
  }
  span {
    min-width: 0;
    padding-block: 8px;
    overflow-wrap: anywhere;
  }
</style>
