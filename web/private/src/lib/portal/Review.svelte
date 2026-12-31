<!-- All answers as rows, the consent and the button that signs. -->
<script lang="ts">
  import type { Snippet } from "svelte";
  import type { Field } from "@/editor/form";
  import { fieldStates } from "@/editor/rules";
  import { getLocale, t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";
  import Dialog from "@/ui/Dialog.svelte";
  import { isSignature } from "./answers";
  import { answerText, questionTitle } from "./display";
  import Screen from "./Screen.svelte";
  import Who from "./Who.svelte";
  import type { PortalState } from "./state.svelte";

  let { portal, sender, menu }: { portal: PortalState; sender: string; menu: Snippet } = $props();

  let agreed = $state(false);
  let unticked = $state(false);
  let restarting = $state(false);

  const submission = $derived(portal.submission);
  const consent = $derived(portal.data!.consent);
  const consentText = $derived(consent?.texts[getLocale()] ?? consent?.text ?? consent?.texts.en ?? "");
  // Questions, and the values the signer reads and cannot change
  const rows = $derived.by(() => {
    const { form, me } = portal.data!;
    const states = fieldStates(form!.fields, portal.answers);
    const asked = new Set(portal.questions.map((step) => step.key));
    return form!.fields.filter(
      (field) =>
        field.role_id === me.role_id && states.get(field.id)!.visible && (asked.has(field.id) || field.read_only)
    );
  });

  const pictureOf = (field: Field) => {
    const value = portal.values[field.id];
    return typeof value === "string" && value.startsWith("data:image/") ? value : "";
  };
  const titleOf = (id: string) => {
    const { fields } = portal.data!.form!;
    return questionTitle(
      fields.find((field) => field.id === id)!,
      portal.data!.form!
    );
  };
  const asked = (field: Field) => portal.questions.some((step) => step.key === field.id);

  function sign(): void {
    unticked = !agreed;
    if (agreed) {
      void submission.sign();
    }
  }

  const version = $derived(consent?.version);
  // A new text of the consent is not agreed to yet
  $effect.pre(() => {
    if (version) {
      agreed = false;
    }
  });
</script>

{#snippet row(field: Field)}
  <span>{questionTitle(field, portal.data!.form!)}</span>
  {#if pictureOf(field)}
    <img src={pictureOf(field)} alt={isSignature(field.type) ? t("portal.review.signature") : ""} />
  {:else}
    <strong>{answerText(field, portal.values[field.id]) || "—"}</strong>
  {/if}
{/snippet}

<Screen tone="red" {sender} {menu}>
  <h1>{t("portal.review.title")}</h1>
  <Who me={portal.data!.me} />
  <ul>
    {#each rows as field (field.id)}
      <li>
        {#if asked(field)}
          <button type="button" class="row" onclick={() => portal.go({ step: field.id })}>
            {@render row(field)}
            <span class="change">{t("portal.review.change")}</span>
          </button>
        {:else}
          <div class="row">{@render row(field)}</div>
        {/if}
      </li>
    {/each}
  </ul>
  <p><Button kind="link" onclick={() => (restarting = true)}>{t("portal.review.restart")}</Button></p>
  {#if submission.consentChanged}<p role="status">{t("portal.review.consentChanged")}</p>{/if}
  <label class="consent">
    <input type="checkbox" bind:checked={agreed} />
    <span>{consentText}</span>
  </label>
  {#each portal.uploads.errors as [id, upload] (id)}
    <p role="alert">{titleOf(id)}: {upload.error}</p>
  {/each}
  <p role="alert">{unticked && !agreed ? t("portal.review.tick") : submission.message}</p>
  {#snippet footer()}
    <Button kind="link" onclick={() => portal.back()}>{t("common.back")}</Button>
    <Button busy={submission.busy} onclick={sign}>{t("portal.review.sign")}</Button>
  {/snippet}
</Screen>

<Dialog
  bind:open={restarting}
  title={t("portal.review.restartTitle")}
  confirm={t("portal.review.restart")}
  danger
  onconfirm={() => portal.restart()}
>
  <p>{t("portal.review.restartText")}</p>
</Dialog>

<style>
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: flex-end;
    gap: 4px 12px;
    box-sizing: border-box;
    width: 100%;
    min-height: 48px;
    padding: 6px 0;
    border: 0;
    border-bottom: 2px solid var(--line);
    font: 400 16px/1.4 var(--font-text);
    text-align: left;
    color: inherit;
    background: none;
  }
  button {
    cursor: pointer;
  }
  /* The question on the left; the answer and "Change" stay on the right, also on a line of their own */
  .row > :first-child {
    margin-right: auto;
  }
  .change {
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  strong {
    min-width: 0;
    font: 800 22px/1.1 var(--font-display);
    overflow-wrap: anywhere;
  }
  img {
    max-width: 60%;
    max-height: 56px;
    border-radius: 6px;
    background: var(--paper);
  }
  .consent {
    display: flex;
    align-items: flex-start;
    gap: 12px;
    cursor: pointer;
  }
  .consent input {
    flex: none;
    width: 28px;
    height: 28px;
    margin: 0;
    accent-color: var(--ink);
  }
</style>
