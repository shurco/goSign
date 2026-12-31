<!-- One condition: which field, how it is compared and with what -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import FieldInput from "@/ui/Field.svelte";
  import Button from "@/ui/Button.svelte";
  import { hasOptions, type Condition, type Field, type Form, type Operator } from "./form";
  import { displayName } from "./naming";
  import { blockedSource, operatorsFor } from "./rules";

  interface Props {
    form: Form;
    /** The field that the rule belongs to */
    field: Field;
    condition: Condition;
    onchange: (condition: Condition, input?: string) => void;
    onremove: () => void;
    onblur: () => void;
  }

  let { form, field, condition, onchange, onremove, onblur }: Props = $props();

  const source = $derived(form.fields.find((item) => item.id === condition.field_id));
  const operators = $derived(source ? operatorsFor(source.type) : []);
  const compares = $derived(!["is_empty", "is_not_empty"].includes(condition.op));
  const value = $derived(String(condition.value ?? ""));

  function sourceOptions(): { value: string; label: string }[] {
    return form.fields
      .filter((item) => item.id !== field.id && !blockedSource(form, field, item))
      .map((item) => ({ value: item.id, label: displayName(item, form) }));
  }

  const blocked = $derived(
    form.fields.flatMap((item) => {
      const why = item.id === field.id ? null : blockedSource(form, field, item);
      return why ? [`${displayName(item, form)}: ${t(`layout.rule.blocked.${why}`)}`] : [];
    })
  );

  function choose(id: string): void {
    const next = form.fields.find((item) => item.id === id)!;
    const op = operatorsFor(next.type)[0];
    onchange({ field_id: id, op, value: hasOptions(next.type) ? (next.options[0]?.label ?? "") : "" });
  }

  function compare(op: Operator): void {
    const empty = op === "is_empty" || op === "is_not_empty";
    const fallback = source && hasOptions(source.type) ? (source.options[0]?.label ?? "") : "";
    onchange({ ...condition, op, value: empty ? null : value || fallback });
  }

  const operatorLabel = (op: Operator) =>
    source?.type === "checkbox" ? t(`layout.rule.box.${op}`) : t(`layout.rule.op.${op}`);
</script>

<div class="condition">
  <FieldInput
    label={t("layout.rule.ifField")}
    type="select"
    options={sourceOptions()}
    hint={blocked.join("; ")}
    bind:value={() => condition.field_id, choose}
  />
  <FieldInput
    label={t("layout.rule.operator")}
    type="select"
    options={operators.map((op) => ({ value: op, label: operatorLabel(op) }))}
    bind:value={() => condition.op, (op) => compare(op as Operator)}
  />
  {#if compares && source && hasOptions(source.type)}
    <FieldInput
      label={t("layout.rule.value")}
      type="select"
      options={source.options.map((option) => ({ value: option.label, label: option.label }))}
      bind:value={() => value, (next) => onchange({ ...condition, value: next })}
    />
  {:else if compares}
    <FieldInput
      label={t("layout.rule.value")}
      type={source?.type === "date" ? "date" : source?.type === "number" ? "number" : "text"}
      {onblur}
      bind:value={() => value, (next) => onchange({ ...condition, value: next }, "value")}
    />
  {/if}
  {#if source?.type === "date" && ["greater_than", "less_than"].includes(condition.op)}
    <p role="alert">{t("layout.rule.datesNotCompared")}</p>
  {/if}
  <Button kind="link" onclick={onremove}>{t("layout.rule.removeCondition")}</Button>
</div>

<style>
  .condition {
    display: flex;
    flex-direction: column;
    align-items: stretch;
    gap: 6px;
    padding-left: 8px;
    border-left: 3px solid var(--line);
  }
  p {
    margin: 0;
    font-weight: 600;
    color: var(--red);
  }
</style>
