<!-- What stops the sending, what to think about, and the buttons that send. -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";
  import type { Way } from "./send";
  import type { Sending } from "./sending.svelte";

  interface Props {
    sending: Sending;
    /** False: the server cannot send emails, only links can be had */
    mail: boolean;
    serverAdmin: boolean;
    onsend: (way: Way) => void;
    /** Opens the editor at a field, or at the start */
    onfix: (fieldId: string) => void;
  }

  let { sending, mail, serverAdmin, onsend, onfix }: Props = $props();

  const main = $derived<Way>(mail ? "send" : "links");
  const unsaved = $derived(!["saved", "pending"].includes(sending.autosave.state));
  const saved = $derived(sending.autosave.state === "saved" && sending.autosave.savedAt > 0);

  function focus(field: string): void {
    const place = document.querySelector<HTMLElement>(`[data-field="${field}"]`);
    place?.scrollIntoView?.({ block: "center" });
    place?.querySelector<HTMLElement>("input, button")?.focus();
  }
</script>

{#if sending.problems.length}
  <ul class="problems" role="alert">
    {#each sending.problems as problem (problem.field)}
      <li><button type="button" onclick={() => focus(problem.field)}>{problem.text}</button></li>
    {/each}
  </ul>
{/if}

<div class="refusal" role="alert">
  {#if sending.refusal}
    <p>{sending.refusal}</p>
  {/if}
  {#if sending.refused.length}
    <ul>
      {#each sending.refused as refused (refused.id)}
        <li>
          {#if refused.name}<strong>{t("send.field", { name: refused.name })}</strong>{/if}
          <span>{refused.text}</span>
          {#if !sending.own}
            <Button kind="link" onclick={() => onfix(refused.id)}>{t("send.openEditor")}</Button>
          {/if}
        </li>
      {/each}
    </ul>
  {/if}
</div>

{#if sending.warnings.length}
  <ul class="warnings">
    {#each sending.warnings as warning (warning)}
      <li>{warning}</li>
    {/each}
  </ul>
{/if}

<div class="bar">
  <p class="state" role="status">
    {#if unsaved}{t("send.notSaved")}{:else if saved}{t("send.saved")}{/if}
  </p>
  <div class="buttons">
    <Button
      busy={sending.busy === main}
      disabled={!!sending.busy && sending.busy !== main}
      onclick={() => onsend(main)}
    >
      {mail ? t("send.send") : t("send.getLinks")}
    </Button>
    {#if mail}
      <Button
        kind="small"
        busy={sending.busy === "links"}
        disabled={sending.busy === "send"}
        onclick={() => onsend("links")}
      >
        {t("send.getLinksOnly")}
      </Button>
    {/if}
  </div>
  {#if !mail}
    <p class="reason">
      {t("send.noMail")}
      {#if serverAdmin}<a href="/settings/smtp">{t("send.setUpMail")}</a>{/if}
    </p>
  {/if}
</div>

<style>
  ul {
    margin: 0 0 12px;
    padding: 0;
    list-style: none;
  }
  .problems button {
    min-height: 32px;
    padding: 2px 0;
    border: 0;
    font: 600 15px/1.4 var(--font-text);
    text-align: left;
    color: var(--error);
    background: none;
    text-decoration: underline;
    text-underline-offset: 3px;
    cursor: pointer;
  }
  .refusal {
    color: var(--error);
    overflow-wrap: anywhere;
  }
  .refusal p,
  .refusal li {
    margin: 0 0 8px;
  }
  .refusal strong,
  .refusal span {
    display: block;
  }
  .refusal p {
    font-weight: 600;
  }
  .warnings li {
    margin-bottom: 6px;
    padding: 8px 12px;
    border-radius: 10px;
    color: var(--ink);
    background: var(--yellow);
  }
  .state,
  .reason {
    margin: 0 0 6px;
    font-size: 13px;
    color: var(--text-2);
  }
  .state:empty {
    margin: 0;
  }
  .reason {
    margin-top: 8px;
  }
  .buttons {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }

  @media (max-width: 959.98px) {
    .bar {
      position: sticky;
      bottom: 0;
      margin-inline: calc(-1 * var(--gutter));
      padding: 12px var(--gutter) max(12px, env(safe-area-inset-bottom));
      border-top: 1px solid var(--line);
      background: var(--paper);
    }
    .buttons {
      flex-flow: row wrap-reverse;
      justify-content: flex-end;
      align-items: center;
    }
  }
</style>
