<script lang="ts" module>
  export interface EmailTemplate {
    name: string;
    locale: string;
    subject?: string;
    content: string;
    /** Written by the organization */
    custom: boolean;
    editable: boolean;
    updated_at?: string;
  }

  export interface EmailDraft {
    subject: string;
    content: string;
    /** The texts have come from the own English email */
    english: boolean;
    /** The texts as they were at the start */
    was: string;
  }

  /** What a text can have in double braces, see documentVariables in internal/mail */
  const VARIABLES = [
    "RecipientName",
    "DocumentName",
    "SigningLink",
    "ExpiresAt",
    "SenderName",
    "CustomMessage",
    "SignerName",
    "Reason"
  ];

  /** These emails are useless without the link, the server does not save them without it */
  const NEEDS_LINK = ["invitation", "reminder"];
</script>

<script lang="ts">
  import { onMount } from "svelte";
  import { d, SUPPORTED_LOCALES, t, type Locale } from "@/i18n/index.svelte";
  import { ApiError, apiPut } from "@/services/api";
  import { errorText } from "@/services/api-errors";
  import Button from "@/ui/Button.svelte";
  import Field from "@/ui/Field.svelte";
  import { toast } from "@/ui/toast.svelte";
  import { emailPage, fill } from "./preview";

  interface Props {
    template: Pick<EmailTemplate, "name" | "locale" | "custom" | "updated_at">;
    draft: Pick<EmailDraft, "subject" | "content" | "english">;
    /** The other half of the email: the frame around a text, or a text for the frame */
    other: string;
    /** Example values of the preview */
    values: Record<string, string>;
    /** With the texts that were sent: the draft may have changed since */
    onsaved: (saved: EmailTemplate, sent: Pick<EmailDraft, "subject" | "content">) => void;
    ondelete: () => void;
  }

  let { template, draft = $bindable(), other, values, onsaved, ondelete }: Props = $props();

  let busy = $state(false);
  let problem = $state("");
  /** The reason of the server: the line and what is wrong there */
  let detail = $state("");
  let editor: HTMLElement;

  const frame = $derived(template.name === "base");
  const title = $derived(
    `${t(`orgPrefs.templates.${template.name}`)}, ${SUPPORTED_LOCALES[template.locale as Locale]}`
  );
  const noLink = $derived(NEEDS_LINK.includes(template.name) && !/\{\{-?\s*\.SigningLink\s*-?\}\}/.test(draft.content));
  const page = $derived(emailPage(frame ? draft.content : other, frame ? other : draft.content, values));

  const inserts = $derived([
    ...(frame ? [{ code: '{{template "content" .}}', label: t("orgPrefs.variables.content") }] : []),
    ...VARIABLES.map((name) => ({ code: `{{.${name}}}`, label: t(`orgPrefs.variables.${name}`) }))
  ]);

  onMount(() => editor.scrollIntoView?.({ block: "nearest" }));

  /** At the cursor, or in place of what is selected */
  function insert(code: string): void {
    const area = editor.querySelector("textarea")!;
    area.setRangeText(code, area.selectionStart, area.selectionEnd, "end");
    draft.content = area.value;
    area.focus();
  }

  async function save(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    if (busy) {
      return;
    }
    busy = true;
    problem = detail = "";
    const { subject, content } = draft;
    try {
      const { data } = await apiPut<{ template: EmailTemplate }>(
        `/settings/email/templates/${template.name}?locale=${template.locale}`,
        { subject: frame ? "" : subject, content }
      );
      toast(t("orgPrefs.emailSaved"));
      onsaved(data.template, { subject, content });
    } catch (error) {
      console.error("Failed to save the email:", error);
      problem = errorText(error);
      detail = error instanceof ApiError && error.code === "email_template_invalid" ? error.message : "";
    } finally {
      busy = false;
    }
  }
</script>

<div class="editor" bind:this={editor}>
  <form novalidate onsubmit={save}>
    <h2>{title}</h2>
    {#if !template.custom}
      <p>{t(draft.english ? "orgPrefs.fromEnglish" : "orgPrefs.builtInSent")}</p>
    {/if}
    {#if !frame}
      <Field label={t("orgPrefs.subject")} name="subject" hint={t("orgPrefs.subjectHint")} bind:value={draft.subject} />
    {/if}
    {#if template.updated_at}
      <p class="changed">{t("orgPrefs.changed", { date: d(template.updated_at) })}</p>
    {/if}
    <div class="text">
      <Field
        label={t("orgPrefs.content")}
        type="textarea"
        name="content"
        spellcheck={false}
        bind:value={draft.content}
      />
    </div>
    {#if noLink}
      <p class="warning" role="status">{t("orgPrefs.noLink")}</p>
    {/if}
    <div>
      <p>{t("orgPrefs.insert")}</p>
      <ul>
        {#each inserts as { code, label } (code)}
          <li><button type="button" title={code} onclick={() => insert(code)}>{label}</button></li>
        {/each}
      </ul>
    </div>
    {#if problem}
      <div class="problem" role="alert">
        <p>{problem}</p>
        {#if detail}
          <p><code>{detail}</code></p>
        {/if}
      </div>
    {/if}
    <div class="actions">
      <Button type="submit" {busy}>{t("common.save")}</Button>
      {#if template.custom}
        <Button kind="small" onclick={ondelete}>{t("common.delete")}</Button>
      {/if}
    </div>
    {#if template.custom}
      <p class="changed">{t("orgPrefs.deleteHint")}</p>
    {/if}
  </form>

  <div>
    <h2>{t("orgPrefs.preview")}</h2>
    {#if !frame}
      <p class="heading">{fill(draft.subject, values)}</p>
    {/if}
    <iframe title={t("orgPrefs.previewLabel")} sandbox="" srcdoc={page}></iframe>
  </div>
</div>

<style>
  .editor {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 320px), 1fr));
    align-items: start;
    gap: 24px;
    padding-block: 16px 24px;
  }
  form {
    display: grid;
    gap: 14px;
    min-width: 0;
  }
  h2 {
    margin: 0;
  }
  p {
    margin: 0;
  }
  .editor > div {
    min-width: 0;
  }
  .text :global(textarea) {
    min-height: 260px;
    font:
      14px/1.4 ui-monospace,
      Menlo,
      monospace;
  }
  .changed {
    font-size: 14px;
    color: var(--text-2);
  }
  .warning {
    padding: 10px 14px;
    border-radius: 12px;
    background: var(--yellow);
  }
  ul {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin: 6px 0 0;
    padding: 0;
    list-style: none;
  }
  li button {
    min-height: 36px;
    padding: 4px 12px;
    border: 1.5px solid var(--ink);
    border-radius: 18px;
    font: inherit;
    font-size: 13px;
    color: var(--ink);
    background: var(--paper);
    cursor: pointer;
  }
  .problem {
    font-weight: 600;
    color: var(--error);
    overflow-wrap: anywhere;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px;
  }
  .heading {
    margin-bottom: 8px;
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  iframe {
    display: block;
    box-sizing: border-box;
    width: 100%;
    height: 460px;
    border: 2px solid var(--ink);
    border-radius: 12px;
  }
</style>
