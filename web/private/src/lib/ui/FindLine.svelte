<!-- Search and order of a list in one line: no frame around the search, names only read aloud. -->
<script lang="ts" generics="T extends string">
  import type { Snippet } from "svelte";

  interface Props {
    search: string;
    /** Name of the search field, shown in it while it is empty */
    searchLabel: string;
    order: T;
    orderLabel: string;
    orders: readonly { value: T; label: string }[];
    /** A button after the two */
    children?: Snippet;
  }

  let { search = $bindable(), searchLabel, order = $bindable(), orderLabel, orders, children }: Props = $props();
</script>

<div class="find">
  <input
    type="search"
    aria-label={searchLabel}
    placeholder={searchLabel}
    value={search}
    oninput={(event) => (search = event.currentTarget.value)}
  />
  <select aria-label={orderLabel} value={order} onchange={(event) => (order = event.currentTarget.value as T)}>
    {#each orders as option (option.value)}
      <option value={option.value}>{option.label}</option>
    {/each}
  </select>
  {@render children?.()}
</div>

<style>
  .find {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px;
  }
  input,
  select {
    box-sizing: border-box;
    min-height: 44px;
    margin: 0;
    font: 400 15px/1.4 var(--font-text);
    color: var(--ink);
    background-color: var(--paper);
  }
  input {
    width: 230px;
    padding: 0;
    border: 0;
    border-bottom: 3px solid var(--on-band);
    border-radius: 0;
  }
  ::placeholder {
    color: var(--ink-2);
    opacity: 1;
  }
  select {
    padding: 0 8px;
    border: 2px solid var(--field-border);
    border-radius: 10px;
  }

  @media (max-width: 767.98px) {
    .find,
    input {
      width: 100%;
    }
    /* A smaller text makes the phone zoom in on a field */
    input,
    select {
      font-size: 16px;
    }
  }
</style>
