<script lang="ts">
  import type { HTMLInputAttributes } from "svelte/elements";
  import { t } from "@/i18n/index.svelte";
  import InkLine from "./InkLine.svelte";

  type Native = Pick<
    HTMLInputAttributes,
    | "name"
    | "form"
    | "autocomplete"
    | "placeholder"
    | "required"
    | "disabled"
    | "readonly"
    | "minlength"
    | "maxlength"
    | "min"
    | "max"
    | "step"
    | "inputmode"
    | "spellcheck"
  >;

  interface Props extends Native {
    label: string;
    value: string;
    type?:
      "text" | "email" | "password" | "number" | "tel" | "url" | "search" | "date" | "color" | "textarea" | "select";
    /** Options of a "select" */
    options?: readonly { value: string; label: string }[];
    /** Read aloud when it appears. The field is marked as wrong while it is not empty. */
    error?: string;
    hint?: string;
    /** A secret is on the server already: says so and that an empty field keeps it */
    saved?: boolean;
    /** Large field with a line instead of a frame, for a band: false is dots, true is a drawn line */
    ink?: boolean;
    onblur?: () => void;
  }

  let {
    label,
    value = $bindable(),
    type = "text",
    options = [],
    error = "",
    hint = "",
    saved = false,
    ink,
    onblur,
    ...native
  }: Props = $props();

  const id = $props.id();
  let shown = $state(false);

  const note = $derived([hint, saved ? t("ui.savedSecret") : ""].filter(Boolean).join(" "));
  // The loops follow what is typed only in a plain text field, never a password
  const inkStep = $derived({
    label: (type === "text" || type === "email") && value ? value : label,
    state: ink ? ("done" as const) : ("waiting" as const)
  });

  const control = $derived({
    id,
    "aria-invalid": error ? ("true" as const) : undefined,
    "aria-describedby": [note && `${id}-note`, `${id}-error`].filter(Boolean).join(" ")
  });
</script>

<div class={["field", { large: ink !== undefined, wrong: error }]}>
  <div class="top">
    <label for={id}>{label}</label>
    {#if type === "password"}
      <button
        type="button"
        aria-label="{shown ? t('ui.hide') : t('ui.show')}: {label}"
        aria-controls={id}
        onclick={() => (shown = !shown)}
      >
        {shown ? t("ui.hide") : t("ui.show")}
      </button>
    {/if}
  </div>

  {#if type === "textarea"}
    <textarea
      {...control}
      name={native.name}
      placeholder={native.placeholder}
      required={native.required}
      disabled={native.disabled}
      readonly={native.readonly}
      maxlength={native.maxlength}
      spellcheck={native.spellcheck}
      rows="4"
      bind:value
      {onblur}></textarea>
  {:else if type === "select"}
    <select
      {...control}
      name={native.name}
      required={native.required}
      disabled={native.disabled}
      autocomplete={native.autocomplete}
      bind:value
      {onblur}
    >
      {#each options as option (option.value)}
        <option value={option.value}>{option.label}</option>
      {/each}
    </select>
  {:else}
    <input
      {...native}
      {...control}
      type={shown && type === "password" ? "text" : type}
      {value}
      oninput={(event) => (value = event.currentTarget.value)}
      {onblur}
    />
  {/if}

  {#if ink !== undefined}
    <InkLine steps={[inkStep]} size="row" fresh={ink ? 0 : undefined} label="" />
  {/if}
  {#if note}
    <p id="{id}-note" class="note">{note}</p>
  {/if}
  <p id="{id}-error" class="error" aria-live="polite">{error}</p>
</div>

<style>
  .field {
    min-width: 0;
    font: 400 15px/1.4 var(--font-text);
    color: var(--text);
  }

  .top {
    display: flex;
    align-items: end;
    justify-content: space-between;
    gap: 12px;
    margin-bottom: 4px;
  }
  label {
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  button {
    position: relative;
    flex: none;
    padding: 0;
    border: 0;
    font: inherit;
    color: inherit;
    background: none;
    text-decoration: underline;
    text-underline-offset: 3px;
    cursor: pointer;
  }
  /* 44 px to press in a line of text */
  button::after {
    content: "";
    position: absolute;
    inset: -19px -8px -4px;
  }

  input,
  textarea,
  select {
    display: block;
    box-sizing: border-box;
    width: 100%;
    min-height: 44px;
    margin: 0;
    padding: 0 11px;
    border: 2px solid var(--field-border);
    border-radius: 10px;
    font: inherit;
    color: var(--ink);
    background-color: var(--paper);
  }
  textarea {
    padding-block: 9px;
    resize: vertical;
  }
  input[type="color"] {
    width: 86px;
    padding: 3px;
  }
  ::placeholder {
    color: var(--ink-2);
    opacity: 1;
  }
  :disabled {
    opacity: 0.6;
  }
  .wrong :is(input, textarea, select) {
    border-color: var(--red);
  }
  /* A red frame alone is lost on a red band: the ring takes the colour of the text there */
  .wrong:not(.large) :is(input, textarea, select) {
    box-shadow: 0 0 0 3px var(--error);
  }

  .large :is(input, select) {
    min-height: 54px;
    padding: 0;
    border: 0;
    border-radius: 0;
    font: 600 34px/1.2 var(--font-display);
    color: inherit;
    background-color: transparent;
  }
  .large option {
    color: var(--ink);
    background: var(--paper);
  }
  .large ::placeholder {
    color: inherit;
  }

  .note,
  .error {
    margin: 4px 0 0;
    font-size: 14px;
    overflow-wrap: anywhere;
  }
  .note {
    color: var(--text-2);
  }
  .error {
    font-weight: 600;
    color: var(--error);
  }
  .error:empty {
    margin: 0;
  }

  /* A smaller text makes the phone zoom in on a field */
  @media (max-width: 767px) {
    .field:not(.large) :is(input, textarea, select) {
      font-size: 16px;
    }
  }
</style>
