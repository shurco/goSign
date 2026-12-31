<!-- What every field has: whether it has to be answered, by whom and in which turn -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";
  import FieldInput from "@/ui/Field.svelte";
  import Icon from "@/ui/Icon.svelte";
  import { requestRemoval } from "./actions";
  import { canBeReadOnly } from "./commands/factory";
  import { moveField } from "./commands/fields";
  import type { Field } from "./form";
  import type { Screen } from "./screen.svelte";
  import type { Editor } from "./state.svelte";
  import { patch } from "./types/patch";
  import Toggle from "./types/Toggle.svelte";

  let { editor, screen, field }: { editor: Editor; screen: Screen; field: Field } = $props();

  const questions = $derived(editor.form.fields.filter((item) => item.role_id === field.role_id));
  const turn = $derived(questions.findIndex((item) => item.id === field.id));

  function shift(by: -1 | 1): void {
    const target = questions[turn + by];
    if (target) {
      editor.run(moveField(field.id, target.id));
    }
  }
</script>

<Toggle
  label={t("layout.required")}
  checked={field.required}
  disabled={field.type === "phone"}
  onchange={(required) => patch(editor, field, { required })}
/>
{#if canBeReadOnly(field.type)}
  <Toggle
    label={t("layout.readOnly")}
    checked={field.read_only}
    onchange={(read_only) => patch(editor, field, { read_only })}
  />
{/if}
<FieldInput
  label={t("layout.whoFills")}
  type="select"
  options={editor.form.roles.map((role) => ({ value: role.id, label: role.name }))}
  bind:value={() => field.role_id, (role_id) => patch(editor, field, { role_id })}
/>
<div class="turn">
  <button type="button" aria-label={t("layout.earlier")} disabled={turn === 0} onclick={() => shift(-1)}>
    <Icon name="chevron-up" size={18} />
  </button>
  <button
    type="button"
    aria-label={t("layout.later")}
    disabled={turn === questions.length - 1}
    onclick={() => shift(1)}
  >
    <Icon name="chevron-down" size={18} />
  </button>
  <span>{t("layout.question", { number: turn + 1, total: questions.length })}</span>
  <Button kind="small" onclick={() => requestRemoval(editor, screen, [field.id])}>{t("common.delete")}</Button>
</div>

<style>
  .turn {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .turn span {
    flex: 1;
  }
  .turn > button:not(:global(.button)) {
    display: grid;
    place-items: center;
    width: 44px;
    height: 44px;
    border: 2px solid var(--ink);
    border-radius: 10px;
    background: none;
    cursor: pointer;
  }
  .turn > button:disabled {
    opacity: 0.35;
  }
</style>
