<!-- Text, phone, number and date. -->
<script lang="ts">
  import type { Field } from "@/editor/form";
  import { t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";
  import TextField from "@/ui/Field.svelte";
  import { keyboardFor } from "./keyboard";

  let { field, label, value, onvalue }: { field: Field; label: string; value: unknown; onvalue: (v: string) => void } =
    $props();

  const text = $derived(String(value ?? ""));
  const number = $derived(field.type === "number");
  const keyboard = $derived(number ? { inputmode: "decimal" as const } : keyboardFor(field));
  const limits = $derived.by(() => {
    const { min, max, step } = field.check;
    return [
      min === null ? "" : t("portal.number.min", { min }),
      max === null ? "" : t("portal.number.max", { max }),
      step === null ? "" : t("portal.number.step", { step })
    ]
      .filter(Boolean)
      .join(", ");
  });

  /** A decimal keyboard of a phone has no minus */
  const negate = () => onvalue(text.startsWith("-") ? text.slice(1) : `-${text}`);
</script>

<div class="answer">
  <TextField
    {label}
    type={field.type === "date" ? "date" : field.type === "phone" ? "tel" : "text"}
    hint={number ? limits : ""}
    {...keyboard}
    bind:value={() => text, onvalue}
    ink
  />
  {#if number}
    <Button kind="small" aria-label={t("portal.number.sign")} onclick={negate}>±</Button>
  {/if}
</div>

<style>
  .answer {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 12px;
  }
  .answer > :global(.field) {
    width: 100%;
  }
  /* The question is the heading above: the label is for reading aloud */
  .answer :global(.top) {
    position: absolute;
    overflow: hidden;
    width: 1px;
    height: 1px;
    clip-path: inset(50%);
  }
</style>
