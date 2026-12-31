<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";
  import Choice from "@/ui/Choice.svelte";
  import { categoryOptions, type Sort, type View } from "./view";

  interface Props {
    view: View;
    canCreate: boolean;
    onchange: (patch: Partial<View>, replace?: boolean) => void;
    onnewfolder: () => void;
  }

  let { view, canCreate, onchange, onnewfolder }: Props = $props();

  const sorts = $derived([
    { value: "name", label: t("library.sortName") },
    { value: "new", label: t("library.sortNew") },
    { value: "used", label: t("library.sortUsed") }
  ]);
</script>

<div class="filters">
  <Choice
    kind="tags"
    label={t("templates.category")}
    options={[{ value: "", label: t("library.all") }, ...categoryOptions()]}
    bind:value={() => view.category, (category) => onchange({ category, open: "" })}
  />
  <div class="rest">
    <!-- The first letter is a step for "Back", the next ones are not -->
    <input
      type="search"
      aria-label={t("templates.searchTemplates")}
      placeholder={t("templates.searchTemplates")}
      value={view.q}
      oninput={(event) => onchange({ q: event.currentTarget.value, open: "" }, view.q !== "")}
    />
    <select
      aria-label={t("library.order")}
      value={view.sort}
      onchange={(event) => onchange({ sort: event.currentTarget.value as Sort })}
    >
      {#each sorts as sort (sort.value)}
        <option value={sort.value}>{sort.label}</option>
      {/each}
    </select>
    {#if canCreate}
      <Button id="new-folder" kind="small" onclick={onnewfolder}>{t("templates.newFolder")}</Button>
    {/if}
  </div>
</div>

<style>
  .filters {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 10px 16px;
    padding: 14px var(--gutter);
  }
  .rest {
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
    .rest,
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
