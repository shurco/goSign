<!-- One signer: who, where the email goes and the place in the order. -->
<script lang="ts">
  import type { RoleTone } from "@/editor/roles";
  import { t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";
  import Field from "@/ui/Field.svelte";
  import type { Person } from "./send";

  interface Props {
    person: Person;
    /** From 1 */
    number: number;
    /** Name of the role in the template */
    role: string;
    tone: RoleTone;
    /** They sign one after another and can be moved */
    ordered: boolean;
    last: boolean;
    error?: string;
    onmove: (by: -1 | 1) => void;
    onme: () => void;
  }

  let { person = $bindable(), number, role, tone, ordered, last, error = "", onmove, onme }: Props = $props();

  const title = $derived(role || t("send.signer", { n: number }));
</script>

<fieldset data-tone={tone}>
  <legend class="unseen">{title}</legend>
  <div class="head">
    <h2>{ordered ? `${number}. ${title}` : title}</h2>
    <Button kind="link" onclick={onme}>{t("send.me")}</Button>
    {#if ordered}
      <button type="button" class="move" aria-label={t("send.up")} disabled={number === 1} onclick={() => onmove(-1)}>
        ↑
      </button>
      <button type="button" class="move" aria-label={t("send.down")} disabled={last} onclick={() => onmove(1)}>
        ↓
      </button>
    {/if}
  </div>
  <div class="fields">
    <Field label={t("send.name")} autocomplete="off" maxlength={255} bind:value={person.name} />
    <div data-field="signer-{number - 1}-email">
      <Field
        label={t("send.email")}
        type="email"
        autocomplete="off"
        maxlength={254}
        spellcheck={false}
        {error}
        bind:value={person.email}
      />
    </div>
    <Field
      label={t("send.phone")}
      type="tel"
      autocomplete="off"
      maxlength={32}
      placeholder={t("common.optional")}
      bind:value={person.phone}
    />
  </div>
</fieldset>

<style>
  fieldset {
    box-sizing: border-box;
    min-width: 0;
    margin: 0 0 10px;
    padding: 12px 14px 4px;
    border: 0;
    border-radius: 16px;
    color: var(--text);
    background: var(--band);
  }
  .head {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px 12px;
    margin-bottom: 6px;
  }
  h2 {
    flex: 1;
    min-width: 0;
    margin: 0;
    font-size: 30px;
    overflow-wrap: anywhere;
  }
  .move {
    width: 44px;
    height: 44px;
    padding: 0;
    border: 0;
    font: 800 24px/1 var(--font-display);
    color: inherit;
    background: none;
    cursor: pointer;
  }
  .move:disabled {
    opacity: 0.25;
    cursor: default;
  }
  .fields {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 170px), 1fr));
    align-items: start;
    gap: 0 10px;
  }
</style>
