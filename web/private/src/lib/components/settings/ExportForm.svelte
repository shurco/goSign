<!-- What goes into a new export of the archive, and why the server does not start it. -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import { ApiError } from "@/services/api";
  import { errorText } from "@/services/api-errors";
  import Button from "@/ui/Button.svelte";
  import Field from "@/ui/Field.svelte";
  import { buildExport, STATES } from "./exports";

  /** `building`: an export is not finished, so the server takes no new one */
  let { building, onbuilt }: { building: boolean; onbuilt: () => Promise<void> } = $props();

  let from = $state("");
  let to = $state("");
  let states = $state<string[]>(["completed"]);
  let busy = $state(false);
  /** Under the fields */
  let wrong = $state<{ from?: string; to?: string; states?: string }>({});
  /** Above the button: what is not about a field */
  let problem = $state("");

  async function build(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    if (busy || building) {
      return;
    }
    const dates = (event.currentTarget as HTMLFormElement).querySelectorAll<HTMLInputElement>('input[type="date"]');
    // A date that is typed in part has an empty value: it would be taken for "no limit"
    const [badFrom, badTo] = [...dates].map((input) => (input.validity.badInput ? t("exports.badDate") : undefined));
    wrong = { from: badFrom, to: badTo };
    problem = "";
    if (badFrom || badTo) {
      return;
    }
    busy = true;
    try {
      await buildExport({ from, to, states });
      await onbuilt();
    } catch (error) {
      const fields = error instanceof ApiError ? error.data?.fields : undefined;
      if (fields) {
        wrong = {
          from: fields.from && t("exports.badDate"),
          to: fields.to && t(from && to && from > to ? "exports.endsBeforeStart" : "exports.badDate"),
          states: fields.states && t("exports.chooseState")
        };
      } else {
        console.error("Failed to start an export:", error);
        problem = errorText(error);
        await onbuilt(); // the list may have what the refusal is about
      }
    } finally {
      busy = false;
    }
  }
</script>

<form novalidate onsubmit={build}>
  <div class="dates">
    <Field label={t("exports.from")} type="date" name="from" max="9999-12-31" error={wrong.from} bind:value={from} />
    <Field label={t("exports.to")} type="date" name="to" max="9999-12-31" error={wrong.to} bind:value={to} />
  </div>
  <p class="hint">{t("exports.datesHint")}</p>
  <fieldset aria-describedby="export-states-error">
    <legend>{t("exports.which")}</legend>
    <div class="states">
      {#each STATES as state (state)}
        <label>
          <input type="checkbox" name="states" value={state} bind:group={states} />
          {t(`exports.states.${state}`)}
        </label>
      {/each}
    </div>
    <p id="export-states-error" class="error" aria-live="polite">{wrong.states}</p>
  </fieldset>
  {#if problem}
    <p class="error" role="alert">{problem}</p>
  {/if}
  <div class="actions">
    <Button type="submit" {busy} disabled={building}>{t("exports.build")}</Button>
    {#if building}
      <p class="hint">{t("apiErrors.export_in_progress")}</p>
    {/if}
  </div>
</form>

<style>
  form {
    display: grid;
    gap: 12px;
    padding: 16px;
    border: 2px solid var(--ink);
    border-radius: 12px;
  }
  .dates,
  .states {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 0 18px;
  }
  fieldset {
    min-width: 0;
    margin: 0;
    padding: 0;
    border: 0;
  }
  legend {
    padding: 0;
    font-weight: 600;
  }
  label {
    display: flex;
    align-items: center;
    gap: 10px;
    min-height: 44px;
    overflow-wrap: anywhere;
    cursor: pointer;
  }
  input {
    flex: none;
    width: 22px;
    height: 22px;
    margin: 0;
    accent-color: var(--ink);
  }
  p {
    margin: 0;
  }
  .hint {
    font-size: 14px;
    color: var(--text-2);
  }
  .error {
    font-weight: 600;
    color: var(--error);
  }
  .error:empty {
    display: none;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 14px;
  }

  @media (max-width: 767.98px) {
    .dates,
    .states {
      grid-template-columns: minmax(0, 1fr);
      gap: 0;
    }
    .dates {
      gap: 12px;
    }
  }
</style>
