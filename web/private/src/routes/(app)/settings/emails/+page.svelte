<!--
  The emails of the organization: a table of emails by languages, on a narrow window a list with
  the languages of each email. The editor of the chosen one is below the table, or below its email.
-->
<script lang="ts" module>
  import { SvelteSet } from "svelte/reactivity";

  // A deleted text reaches the server only after the time to undo it, also if the page was left
  const deleting = new SvelteSet<string>();
  const deleted = $state({ count: 0 });
</script>

<script lang="ts">
  import { untrack } from "svelte";
  import LeaveGuard from "@/components/settings/LeaveGuard.svelte";
  import Loaded from "@/components/settings/Loaded.svelte";
  import { useCurrentUser } from "@/composables/useCurrentUser.svelte";
  import { d, SUPPORTED_LOCALES, t } from "@/i18n/index.svelte";
  import type { BrandSettings } from "@/models";
  import { apiDelete, apiGet } from "@/services/api";
  import { inkOn } from "@/ui/contrast";
  import { deferred } from "@/ui/toast.svelte";
  import EmailEditor, { type EmailDraft, type EmailTemplate } from "./EmailEditor.svelte";

  const currentUser = useCurrentUser();
  const locales = Object.entries(SUPPORTED_LOCALES);

  let loader: Loaded;
  /** The emails that can be changed, in all languages */
  let templates = $state.raw<EmailTemplate[]>([]);
  let brand = $state.raw<Partial<BrandSettings>>({});
  /** Stands in for an empty name of the brand */
  let organization = $state("");
  /** Key of the email in the editor */
  let selected = $state("");
  /** By key. They stay while another email is open, so that nothing typed is lost. */
  const drafts = $state<Record<string, EmailDraft>>({});

  const key = ({ name, locale }: { name: string; locale: string }): string => `${name}.${locale}`;
  const find = (name: string, locale: string): EmailTemplate | undefined =>
    templates.find((template) => template.name === name && template.locale === locale);
  /** The emails with their text in every language, and the one of each that is open */
  const rows = $derived(
    [...new Set(templates.map((template) => template.name))].map((name) => {
      const cells = locales.flatMap(([code, language]) => {
        const template = find(name, code);
        return template ? [{ id: key(template), code, language, template }] : [];
      });
      return { name, cells, shown: cells.find((cell) => cell.id === selected && drafts[selected]) };
    })
  );
  const changed = ({ subject, content, was }: EmailDraft): boolean => JSON.stringify([subject, content]) !== was;
  const unsaved = (id: string): boolean => !!drafts[id] && changed(drafts[id]);
  const dirty = $derived(Object.values(drafts).some(changed));

  async function load(): Promise<void> {
    const [emails, branding] = await Promise.all([
      apiGet<{ templates?: EmailTemplate[] }>("/settings/email/templates"),
      // Only the preview needs it
      apiGet<{ branding?: BrandSettings; organization_name?: string }>("/settings/branding").catch(() => null)
    ]);
    templates = (emails.data.templates ?? []).filter((template) => template.editable);
    brand = branding?.data.branding ?? {};
    organization = branding?.data.organization_name ?? "";
  }

  $effect(() => {
    if (deleted.count) {
      untrack(() => loader?.reload());
    }
  });

  /** The text that the editor starts with: a new translation starts from the own English text */
  function start(template: EmailTemplate): EmailDraft {
    const own = !template.custom && template.locale !== "en" ? find(template.name, "en") : undefined;
    const english = !!own?.custom && !deleting.has(key(own));
    const { subject = "", content } = english ? own! : template;
    return { subject, content, english, was: JSON.stringify([subject, content]) };
  }

  function open(template: EmailTemplate): void {
    const id = key(template);
    if (!drafts[id] || !changed(drafts[id])) {
      drafts[id] = start(template);
    }
    selected = id;
  }

  function saved(template: EmailTemplate, sent: Pick<EmailDraft, "subject" | "content">): void {
    const id = key(template);
    const draft = drafts[id];
    templates = templates.map((other) => (key(other) === id ? template : other));
    drafts[id] = start(template);
    // What was typed while the request ran is not saved yet
    if (draft && (draft.subject !== sent.subject || draft.content !== sent.content)) {
      Object.assign(drafts[id], { subject: draft.subject, content: draft.content });
    }
  }

  function remove(template: EmailTemplate): void {
    const id = key(template);
    const draft = drafts[id];
    deferred({
      message: t("orgPrefs.emailDeleted"),
      apply: () => {
        deleting.add(id);
        delete drafts[id];
        selected = "";
      },
      revert: () => {
        deleting.delete(id);
        drafts[id] = draft;
      },
      commit: async (init) => {
        await apiDelete(`/settings/email/templates/${template.name}?locale=${template.locale}`, init);
        deleting.delete(id);
        deleted.count++;
      }
    });
  }

  function values(): Record<string, string> {
    const { first_name = "", last_name = "" } = currentUser.userData ?? {};
    return {
      RecipientName: "Mira",
      DocumentName: t("orgPrefs.sample.documentName"),
      SigningLink: "https://sign.example.test/s/k7Qm",
      ExpiresAt: d(Date.now() + 7 * 24 * 3600 * 1000),
      SenderName: `${first_name} ${last_name}`.trim(),
      CustomMessage: t("orgPrefs.sample.customMessage"),
      SignerName: "Mira",
      Reason: t("orgPrefs.sample.reason"),
      // As brandValues of internal/mail does it. What is not here counts as empty in an {{if}}.
      "Branding.CompanyName": brand.name || organization || "Firmisto",
      "Branding.PrimaryColor": brand.color || "#160a06",
      "Branding.TextColor": brand.color ? inkOn(brand.color) : "#ffffff",
      "Branding.EmailFooterText": brand.email_footer ?? ""
    };
  }
</script>

<LeaveGuard {dirty} />

<section>
  <h2 class="unseen">{t("prefs.sections.emails")}</h2>
  <p>{t("orgPrefs.emailsHint")}</p>
  <Loaded bind:this={loader} {load}>
    <div class="matrix">
      <span></span>
      {#each locales as [code] (code)}
        <span class="head" aria-hidden="true">{code}</span>
      {/each}
      {#each rows as { name, cells, shown } (name)}
        <div class="email" role="group" aria-labelledby="email-{name}">
          <h3 id="email-{name}">{t(`orgPrefs.templates.${name}`)}</h3>
          <div class="cells">
            {#each cells as { id, code, language, template } (code)}
              <button
                type="button"
                data-email={id}
                class={{ own: template.custom }}
                disabled={deleting.has(id)}
                aria-pressed={selected === id}
                onclick={() => open(template)}
              >
                <span class="unseen">
                  {[
                    t(`orgPrefs.templates.${name}`),
                    language,
                    t(template.custom ? "orgPrefs.own" : "orgPrefs.builtIn"),
                    unsaved(id) ? t("orgPrefs.unsaved") : ""
                  ]
                    .filter(Boolean)
                    .join(", ")}
                </span>
                <span aria-hidden="true">
                  <span class="code">{code}</span>
                  {template.custom ? t("orgPrefs.ownText") : "+"}{unsaved(id) ? " •" : ""}
                </span>
              </button>
            {/each}
          </div>
          {#if shown}
            <div class="open">
              {#key selected}
                <EmailEditor
                  template={shown.template}
                  bind:draft={drafts[selected]}
                  other={find(name === "base" ? "invitation" : "base", shown.code)?.content ?? ""}
                  values={values()}
                  onsaved={saved}
                  ondelete={() => remove(shown!.template)}
                />
              {/key}
            </div>
          {/if}
        </div>
      {/each}
    </div>
  </Loaded>
</section>

<style>
  p {
    margin: 0 0 14px;
  }
  .matrix {
    display: grid;
    grid-template-columns: 150px repeat(7, minmax(0, 1fr));
    align-items: center;
    gap: 6px;
  }
  .email,
  .cells {
    display: contents;
  }
  h3 {
    font-size: 25px;
  }
  .head {
    font-size: 13px;
    text-align: center;
    color: var(--text-2);
  }
  button {
    min-width: 0;
    min-height: 44px;
    padding: 2px;
    border: 2px dashed color-mix(in srgb, var(--ink) 40%, transparent);
    border-radius: 10px;
    font: inherit;
    font-size: 13px;
    color: var(--ink);
    background: var(--paper);
    cursor: pointer;
    overflow-wrap: anywhere;
  }
  button.own {
    border: 2px solid var(--ink);
    font-weight: 600;
    background: var(--lilac);
  }
  button[aria-pressed="true"] {
    color: var(--paper);
    background: var(--ink);
  }
  button:disabled {
    opacity: 0.5;
  }
  .code {
    display: none;
  }
  /* In the table the editor comes after all the rows */
  .open {
    grid-column: 1 / -1;
    order: 1;
    min-width: 0;
  }

  @media (max-width: 1023.98px) {
    .matrix,
    .email {
      display: block;
    }
    .matrix > span {
      display: none;
    }
    h3 {
      margin-block: 14px 6px;
    }
    .cells {
      display: grid;
      grid-template-columns: repeat(auto-fill, minmax(64px, 1fr));
      gap: 6px;
    }
    .code {
      display: block;
    }
  }
</style>
