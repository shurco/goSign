<!-- Text, phone, number and date. -->
<script lang="ts">
  import type { Field } from "@/editor/form";
  import { formatDate } from "@/editor/print";
  import { t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";
  import TextField from "@/ui/Field.svelte";
  import { dateIn } from "../answers";
  import { keyboardFor } from "./keyboard";

  let { field, label, value, onvalue }: { field: Field; label: string; value: unknown; onvalue: (v: string) => void } =
    $props();

  const text = $derived(String(value ?? ""));
  const number = $derived(field.type === "number");
  const date = $derived(field.type === "date");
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

  /** By the clock and the time zone of the device of the signer */
  const today = () => onvalue(dateIn(Intl.DateTimeFormat().resolvedOptions().timeZone, new Date()));

  /** A decimal keyboard of a phone has no minus */
  const negate = () => onvalue(text.startsWith("-") ? text.slice(1) : `-${text}`);
</script>

<div class="answer" data-focus>
  <TextField
    {label}
    type={date ? "date" : field.type === "phone" ? "tel" : "text"}
    hint={number ? limits : ""}
    {...keyboard}
    bind:value={() => text, onvalue}
  />
  {#if number}
    <Button kind="small" aria-label={t("portal.number.sign")} onclick={negate}>±</Button>
  {/if}
  {#if date}
    <Button kind="small" onclick={today}>{t("portal.date.today")}</Button>
  {/if}
  <!-- How the date of the browser's own input will stand in the document -->
  {#if date && text}
    <p>{formatDate(text, field.look.format)}</p>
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
  .answer :global(input) {
    min-height: 56px;
    padding-inline: 16px;
    font: 600 28px/1.2 var(--font-display);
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
