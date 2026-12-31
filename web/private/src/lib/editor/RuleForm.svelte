<!-- "Show this field if all of the conditions hold", several such rules -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";
  import FieldInput from "@/ui/Field.svelte";
  import { updateField } from "./commands/fields";
  import ConditionRow from "./ConditionRow.svelte";
  import { hasOptions, RULE_ACTIONS, RULE_MATCHES, type Condition, type Field, type Rule } from "./form";
  import { blockedSource, operatorsFor, rulesArgue } from "./rules";
  import type { Editor } from "./state.svelte";

  let { editor, field, ontry }: { editor: Editor; field: Field; ontry: () => void } = $props();

  const RULE_LIMIT = 20;
  const CONDITION_LIMIT = 100;

  const form = $derived(editor.form);
  const sources = $derived(form.fields.filter((item) => !blockedSource(form, field, item)));
  const conditions = $derived(field.rules.reduce((sum, rule) => sum + rule.when.length, 0));

  function save(rules: Rule[], input = ""): void {
    editor.run(updateField(field.id, { rules }), input ? { merge: { key: `${input}:${field.id}` } } : {});
  }

  function change(at: number, patch: Partial<Rule>, input = ""): void {
    save(
      field.rules
        .map((rule, index) => (index === at ? { ...rule, ...patch } : rule))
        .filter((rule) => rule.when.length),
      input
    );
  }

  function newCondition(): Condition {
    const [source] = sources;
    const op = operatorsFor(source.type)[0];
    const empty = op === "is_empty" || op === "is_not_empty";
    return { field_id: source.id, op, value: empty ? null : hasOptions(source.type) ? source.options[0]?.label : "" };
  }

  const addRule = () => save([...field.rules, { action: "show", match: "all", when: [newCondition()] }]);
</script>

{#each field.rules as rule, at (at)}
  <fieldset>
    <legend>{t("layout.rule.number", { number: at + 1 })}</legend>
    <FieldInput
      label={t("layout.rule.action")}
      type="select"
      options={RULE_ACTIONS.map((value) => ({ value, label: t(`layout.rule.actions.${value}`) }))}
      bind:value={() => rule.action, (action) => change(at, { action: action as Rule["action"] })}
    />
    <FieldInput
      label={t("layout.rule.match")}
      type="select"
      options={RULE_MATCHES.map((value) => ({ value, label: t(`layout.rule.matches.${value}`) }))}
      bind:value={() => rule.match, (match) => change(at, { match: match as Rule["match"] })}
    />
    {#each rule.when as condition, index (index)}
      <ConditionRow
        {form}
        {field}
        {condition}
        onblur={editor.seal}
        onchange={(next, input) =>
          change(
            at,
            { when: rule.when.map((item, i) => (i === index ? next : item)) },
            input && `${input}${at}.${index}`
          )}
        onremove={() => change(at, { when: rule.when.filter((_, i) => i !== index) })}
      />
    {/each}
    {#if sources.length && conditions < CONDITION_LIMIT}
      <Button kind="small" onclick={() => change(at, { when: [...rule.when, newCondition()] })}>
        {t("layout.rule.addCondition")}
      </Button>
    {/if}
  </fieldset>
{/each}

{#if rulesArgue(field.rules)}
  <p class="warning" role="alert">{t("layout.rule.argue")}</p>
{/if}
{#if !sources.length}
  <p>{t("layout.rule.noSources")}</p>
{:else if field.rules.length < RULE_LIMIT && conditions < CONDITION_LIMIT}
  <Button kind="small" onclick={addRule}>{t("layout.rule.addRule")}</Button>
{/if}
{#if field.rules.length}
  <Button kind="small" onclick={ontry}>{t("layout.rule.try")}</Button>
{/if}

<style>
  fieldset {
    display: flex;
    flex-direction: column;
    gap: 8px;
    margin: 0;
    padding: 0;
    border: 0;
  }
  .warning {
    margin: 0;
    font-weight: 600;
    color: var(--red);
  }
</style>
