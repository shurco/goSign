<!-- The brand of the organization: on the page of the settings and in the step of the first start. -->
<script lang="ts">
  import type { Snippet } from "svelte";
  import Loaded from "@/components/settings/Loaded.svelte";
  import { t } from "@/i18n/index.svelte";
  import type { BrandSettings } from "@/models";
  import { apiDelete, apiGet, apiPut } from "@/services/api";
  import { errorText } from "@/services/api-errors";
  import Button from "@/ui/Button.svelte";
  import { inkOn } from "@/ui/contrast";
  import Field from "@/ui/Field.svelte";
  import FileDrop from "@/ui/FileDrop.svelte";
  import { toast } from "@/ui/toast.svelte";
  import BrandPreview from "./BrandPreview.svelte";

  interface Props {
    onsaved?: () => void;
    /** What stands beside the button */
    actions?: Snippet;
  }

  let { onsaved, actions }: Props = $props();

  /** For the guard of the page: one on a page, for all of its forms */
  export function isDirty(): boolean {
    return dirty;
  }

  /** The limit of internal/brand */
  const MAX_LOGO_BYTES = 1 << 20;
  /** What the colour field shows while the organization has no colour of its own */
  const NO_COLOR = "#160a06";

  let form = $state<BrandSettings>({ name: "", color: "", sender_name: "", reply_to: "", email_footer: "" });
  let organization = $state("");
  /** The picture as a data URL, the chosen one is not saved yet */
  let logo = $state("");
  /** The chosen file, null if the logo is the saved one or none */
  let file = $state.raw<File | null>(null);
  let savedLogo = $state("");
  let unchanged = $state("");
  let busy = $state(false);
  let problem = $state("");

  const dirty = $derived(!!unchanged && (JSON.stringify(form) !== unchanged || logo !== savedLogo));

  async function load(): Promise<void> {
    const { data } = await apiGet("/settings/branding");
    form = data.branding;
    organization = data.organization_name;
    logo = savedLogo = data.logo;
    file = null;
    unchanged = JSON.stringify(form);
  }

  function choose(chosen: File): void {
    // A dropped file is not checked against `accept`
    if (!["image/png", "image/jpeg"].includes(chosen.type) || chosen.size > MAX_LOGO_BYTES) {
      toast(t("apiErrors.logo_invalid"), { keep: true });
      return;
    }
    const reader = new FileReader();
    reader.onload = () => {
      logo = String(reader.result);
      file = chosen;
    };
    reader.readAsDataURL(chosen);
  }

  function removeLogo(): void {
    logo = "";
    file = null;
  }

  async function saveLogo(): Promise<void> {
    if (!file) {
      await apiDelete("/settings/branding/logo");
      return;
    }
    const body = new FormData();
    body.append("file", file);
    await apiPut("/settings/branding/logo", body);
  }

  async function save(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    if (busy) {
      return;
    }
    busy = true;
    problem = "";
    const sent = JSON.stringify(form);
    const sentLogo = logo;
    try {
      await apiPut("/settings/branding", { branding: form });
      unchanged = sent;
      if (sentLogo !== savedLogo) {
        await saveLogo();
        savedLogo = sentLogo;
      }
      toast(t("common.saved"));
      onsaved?.();
    } catch (error) {
      console.error("Failed to save the brand:", error);
      problem = errorText(error);
    } finally {
      busy = false;
    }
  }
</script>

<Loaded {load}>
  <div class="two">
    <section>
      <form novalidate onsubmit={save}>
        <Field
          label={t("orgPrefs.companyName")}
          name="company"
          maxlength={100}
          placeholder={organization}
          hint={t("brand.nameHint")}
          bind:value={form.name}
        />
        <div>
          <p class="label">{t("orgPrefs.logo")}</p>
          <FileDrop accept="image/png,image/jpeg" label={t("orgPrefs.chooseImage")} onfile={choose} disabled={busy} />
          <p class="note">{t("brand.logoHint")}</p>
          {#if logo}
            <div class="row">
              <img src={logo} alt={t("orgPrefs.logo")} />
              <Button kind="small" onclick={removeLogo}>{t("orgPrefs.removeLogo")}</Button>
            </div>
          {/if}
        </div>
        <div>
          <Field
            label={t("orgPrefs.color")}
            type="color"
            name="color"
            bind:value={() => form.color || NO_COLOR, (value) => (form.color = value)}
          />
          {#if form.color}
            <div class="row">
              <Button kind="small" onclick={() => (form.color = "")}>{t("brand.defaultColor")}</Button>
            </div>
            <p class="note">{t(inkOn(form.color) === "#fff" ? "orgPrefs.textWhite" : "orgPrefs.textDark")}</p>
          {/if}
        </div>
        <Field
          label={t("brand.senderName")}
          name="sender"
          maxlength={100}
          hint={t("brand.senderHint")}
          bind:value={form.sender_name}
        />
        <Field
          label={t("brand.replyTo")}
          type="email"
          name="reply"
          maxlength={254}
          hint={t("brand.replyHint")}
          bind:value={form.reply_to}
        />
        <Field
          label={t("brand.footer")}
          type="textarea"
          name="footer"
          maxlength={1000}
          hint={t("brand.footerHint")}
          bind:value={form.email_footer}
        />
        {#if problem}
          <p class="problem" role="alert">{problem}</p>
        {/if}
        <div class="actions">
          <Button type="submit" {busy}>{t("common.save")}</Button>
          {@render actions?.()}
        </div>
      </form>
    </section>

    <section>
      <h2>{t("orgPrefs.signerSees")}</h2>
      <BrandPreview brand={form} {organization} {logo} />
    </section>
  </div>
</Loaded>

<style>
  .two {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 280px), 1fr));
    align-items: start;
    gap: 30px;
  }
  .two > section {
    min-width: 0;
    margin: 0;
  }
  form {
    display: grid;
    gap: 14px;
    max-width: 520px;
  }
  p {
    margin: 0;
  }
  .label {
    margin-bottom: 4px;
    padding: 6px 0;
    font-weight: 600;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px;
    margin-top: 10px;
  }
  img {
    max-width: 100%;
    max-height: 60px;
    object-fit: contain;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
  }
  .problem {
    font-weight: 600;
    color: var(--error);
  }
  .note {
    margin-top: 8px;
    font-size: 13px;
    color: var(--text-2);
  }
</style>
