<!-- The fields of the chosen signer, in the order of the questions to them -->
<script lang="ts">
  import { tick } from "svelte";
  import { t } from "@/i18n/index.svelte";
  import FieldLine from "./FieldLine.svelte";
  import { moveField } from "./commands/fields";
  import { repeatedNames } from "./naming";
  import type { Screen } from "./screen.svelte";
  import type { Editor } from "./state.svelte";

  let { editor, screen }: { editor: Editor; screen: Screen } = $props();

  const fields = $derived(editor.form.fields.filter((field) => field.role_id === editor.roleId));
  const repeated = $derived(repeatedNames(editor.form));
  let list = $state<HTMLElement>();
  let dragged = "";

  async function shift(id: string, by: -1 | 1): Promise<void> {
    const target = fields[fields.findIndex((field) => field.id === id) + by];
    if (target && editor.run(moveField(id, target.id))) {
      await tick();
      list?.querySelector<HTMLElement>(`[data-line="${id}"]`)?.focus();
    }
  }
</script>

<div class="lines" bind:this={list}>
  {#if fields.length}
    <ol aria-label={t("layout.fields")}>
      {#each fields as field (field.id)}
        <li
          draggable="true"
          ondragstart={(event) => {
            dragged = field.id;
            event.dataTransfer?.setData("text/plain", field.id);
          }}
          ondragover={(event) => dragged && event.preventDefault()}
          ondrop={(event) => {
            event.preventDefault();
            editor.run(moveField(dragged, field.id));
          }}
          ondragend={() => (dragged = "")}
        >
          <FieldLine {editor} {screen} {field} {repeated} onshift={(by) => shift(field.id, by)} />
        </li>
      {/each}
    </ol>
  {:else}
    <p>{t(screen.narrow ? "layout.noFieldsPhone" : "layout.noFields")}</p>
  {/if}
</div>

<style>
  .lines {
    flex: 1;
    min-height: 80px;
    overflow-y: auto;
    padding: 0 10px 10px;
  }
  ol {
    display: flex;
    flex-direction: column;
    gap: 4px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  p {
    margin: 0;
    padding: 12px;
    border-radius: 10px;
    background: var(--paper);
  }
</style>
