<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";
  import Choice from "@/ui/Choice.svelte";
  import FindLine from "@/ui/FindLine.svelte";
  import { categoryOptions, type Sort, type View } from "./view";

  interface Props {
    view: View;
    canCreate: boolean;
    onchange: (patch: Partial<View>, replace?: boolean) => void;
    onnewfolder: () => void;
  }

  let { view, canCreate, onchange, onnewfolder }: Props = $props();

  const sorts = $derived<{ value: Sort; label: string }[]>([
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
  <!-- The first letter is a step for "Back", the next ones are not -->
  <FindLine
    searchLabel={t("templates.searchTemplates")}
    bind:search={() => view.q, (q) => onchange({ q, open: "" }, view.q !== "")}
    orderLabel={t("library.order")}
    orders={sorts}
    bind:order={() => view.sort, (sort) => onchange({ sort })}
  >
    {#if canCreate}
      <Button id="new-folder" kind="small" onclick={onnewfolder}>{t("templates.newFolder")}</Button>
    {/if}
  </FindLine>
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
</style>
