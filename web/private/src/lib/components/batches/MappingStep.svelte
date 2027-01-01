<!-- Step 2: which column of the file gives what. Columns with clear names are already chosen. -->
<script lang="ts">
  import { errorText } from "@/services/api-errors";
  import { t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";
  import Field from "@/ui/Field.svelte";
  import Actions from "./Actions.svelte";
  import { hasManyRoles, saveMapping, targetLabel, type Batch, type Target } from "./batches";
  import { suggestMapping } from "./match";

  interface Props {
    /** The component is made anew for another bulk send */
    batch: Batch;
    onchecked: (batch: Batch) => void;
    onback: () => void;
  }

  let { batch, onchecked, onback }: Props = $props();

  // svelte-ignore state_referenced_locally
  const suggested = suggestMapping(batch.targets, batch.columns);
  // svelte-ignore state_referenced_locally
  const start = batch.state === "draft" ? suggested : batch.mapping;
  // svelte-ignore state_referenced_locally
  let chosen = $state(Object.fromEntries(batch.targets.map((target) => [target.key, String(start[target.key] ?? "")])));
  let errors = $state<Record<string, string>>({});
  let failure = $state("");
  let busy = $state(false);

  const manyRoles = $derived(hasManyRoles(batch.targets));
  const columns = $derived(batch.columns.map((name, i) => name || t("batches.mapping.column", { n: i + 1 })));
  const unused = $derived(columns.filter((_, i) => !Object.values(chosen).includes(String(i))));
  /** Without these the server takes no choice; a required field without a column is left to its signer */
  const needed = (target: Target) => target.required && target.key.startsWith("signer.");

  function hint(target: Target): string {
    if (!chosen[target.key]) {
      return "";
    }
    const column = Number(chosen[target.key]);
    const value = batch.sample[column] ?? "";
    const example = value ? t("batches.mapping.example", { value }) : "";
    return suggested[target.key] === column ? `${t("batches.mapping.found")} ${example}`.trim() : example;
  }

  async function check(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    errors = Object.fromEntries(
      batch.targets
        .filter((target) => needed(target) && !chosen[target.key])
        .map((target) => [target.key, t("batches.mapping.required")])
    );
    failure = "";
    if (busy || Object.keys(errors).length) {
      return;
    }
    busy = true;
    const mapping = Object.entries(chosen)
      .filter(([, column]) => column)
      .map(([key, column]) => [key, Number(column)]);
    try {
      onchecked(await saveMapping(batch.id, Object.fromEntries(mapping)));
    } catch (error) {
      console.error("Failed to check the rows:", error);
      failure = errorText(error);
    } finally {
      busy = false;
    }
  }
</script>

{#if batch.targets.length}
  <form novalidate onsubmit={check}>
    <p>{t("batches.mapping.intro", { file: batch.file_name, count: batch.total })}</p>
    <div class="grid">
      {#each batch.targets as target (target.key)}
        <Field
          label={targetLabel(target, manyRoles)}
          type="select"
          options={[
            { value: "", label: t(needed(target) ? "batches.mapping.choose" : "batches.mapping.skip") },
            ...columns.map((label, i) => ({ value: String(i), label }))
          ]}
          hint={hint(target)}
          error={errors[target.key]}
          bind:value={chosen[target.key]}
        />
      {/each}
    </div>
    {#if unused.length}
      <p class="unused">{t("batches.mapping.unused", { names: unused.map((name) => `«${name}»`).join(", ") })}</p>
    {/if}
    <p class="failure" role="alert">{failure}</p>
    <Actions>
      <Button type="submit" {busy}>{t("batches.mapping.check")}</Button>
      <Button kind="small" onclick={onback}>{t("common.back")}</Button>
    </Actions>
  </form>
{:else}
  <p role="alert">{t("batches.mapping.gone")}</p>
  <Button kind="small" onclick={onback}>{t("common.back")}</Button>
{/if}

<style>
  .grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(300px, 100%), 1fr));
    align-items: start;
    gap: 12px 20px;
  }
  .unused {
    font-size: 14px;
    color: var(--text-2);
    overflow-wrap: anywhere;
  }
  .failure {
    font-weight: 600;
    color: var(--error);
  }
  .failure:empty {
    margin: 0;
  }
</style>
