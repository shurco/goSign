<!-- The document with answers to try: what the rules hide, ask for or lock -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import { initialValues } from "@/portal/answers";
  import Button from "@/ui/Button.svelte";
  import FieldBox from "./FieldBox.svelte";
  import type { Files } from "./files.svelte";
  import type { Form } from "./form";
  import PageSheet from "./PageSheet.svelte";
  import { dependsOn, fieldStates, type Answers } from "./rules";
  import TryInput from "./TryInput.svelte";

  let { form, files, onclose }: { form: Form; files: Files; onclose: () => void } = $props();

  // Every signer starts where their page does: with the values of the author
  // svelte-ignore state_referenced_locally
  let answers = $state<Answers>(Object.assign({}, ...form.roles.map((role) => initialValues(form, role.id))));
  const sources = $derived(new Set(form.fields.flatMap(dependsOn)));
  const states = $derived(fieldStates(form.fields, answers));

  function open(dialog: HTMLDialogElement) {
    dialog.showModal();
    return () => dialog.close();
  }
</script>

<dialog class="ui" {@attach open} {onclose} aria-label={t("layout.rule.try")}>
  <div class="answers">
    <Button kind="small" onclick={onclose}>{t("common.close")}</Button>
    <p>{t("layout.rule.tryHint")}</p>
    {#each form.fields.filter((field) => sources.has(field.id)) as field (field.id)}
      <TryInput {form} {field} bind:value={answers[field.id]} />
    {/each}
  </div>
  <div class="pages">
    {#each form.pages as page, index (page.id)}
      <PageSheet {page} number={index + 1} width={640} {files}>
        {#each form.fields as field (field.id)}
          {@render places(field, page.id)}
        {/each}
      </PageSheet>
    {/each}
  </div>
</dialog>

{#snippet places(field: Form["fields"][number], pageId: string)}
  {#if states.get(field.id)?.visible}
    {#each field.places as place, at (at)}
      {#if place.page_id === pageId}
        <span class={{ locked: states.get(field.id)?.disabled }}>
          <FieldBox {form} field={{ ...field, required: states.get(field.id)!.required }} {place} index={at} />
        </span>
      {/if}
    {/each}
  {/if}
{/snippet}

<style>
  dialog {
    display: flex;
    gap: 16px;
    width: min(1040px, 100vw - 24px);
    height: calc(100dvh - 24px);
    max-width: none;
    max-height: none;
    padding: 16px;
    border: 0;
    border-radius: 16px;
  }
  dialog::backdrop {
    background: color-mix(in srgb, var(--ink) 50%, transparent);
  }
  .answers {
    display: flex;
    flex: 0 0 260px;
    flex-direction: column;
    gap: 10px;
    overflow-y: auto;
  }
  .pages {
    display: flex;
    flex: 1;
    flex-direction: column;
    gap: 12px;
    overflow: auto;
    background: var(--line);
    padding: 12px;
  }
  .locked {
    opacity: 0.35;
  }
  @media (max-width: 767.98px) {
    dialog {
      flex-direction: column;
    }
  }
</style>
