<!-- What an answer of text or cells has to look like -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import Field from "@/ui/Field.svelte";
  import { CHECK_CHOICES, checkChoice, checkFor, patternError, type CheckChoice } from "../checks";
  import type { Check, Field as FormField } from "../form";
  import type { Editor } from "../state.svelte";
  import { patch, toNumber } from "./patch";

  let { editor, field }: { editor: Editor; field: FormField } = $props();

  const choice = $derived(checkChoice(field.check));
  /** A pattern that the server cannot use stays here and is not saved */
  let typed = $state<string | null>(null);
  const wrong = $derived(typed === null ? "" : patternError(typed));
  // Cells have their own length
  const choices = $derived(CHECK_CHOICES.filter((item) => field.type === "text" || item !== "length"));

  const set = (change: Partial<Check>, input: string) =>
    patch(editor, field, { check: { ...field.check, ...change } }, input);

  function typePattern(pattern: string): void {
    typed = pattern;
    if (!patternError(pattern)) {
      set({ pattern }, "pattern");
    }
  }
</script>

<Field
  label={t("layout.check.label")}
  type="select"
  options={choices.map((value) => ({ value, label: t(`layout.check.${value}`) }))}
  bind:value={
    () => choice,
    (value) => {
      typed = null;
      patch(editor, field, { check: checkFor(value as CheckChoice) });
    }
  }
/>
{#if choice === "length"}
  <div class="pair">
    {#each ["min", "max"] as const as limit (limit)}
      <Field
        label={t(`layout.check.${limit}`)}
        type="number"
        onblur={editor.seal}
        bind:value={() => String(field.check[limit] ?? ""), (text) => set({ [limit]: toNumber(text) }, limit)}
      />
    {/each}
  </div>
{:else if field.check.kind === "pattern"}
  {#if choice === "custom"}
    <Field
      label={t("layout.check.pattern")}
      error={wrong && t(`layout.check.wrong.${wrong}`)}
      onblur={editor.seal}
      bind:value={() => typed ?? field.check.pattern, typePattern}
    />
  {/if}
  <Field
    label={t("layout.check.message")}
    onblur={editor.seal}
    bind:value={() => field.check.message, (message) => set({ message }, "message")}
  />
{/if}

<style>
  .pair {
    display: flex;
    gap: 8px;
  }
</style>
