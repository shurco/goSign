<!-- Hidden in the menu (see sections.ts) until the brand reaches the signing page. -->
<script lang="ts">
  import LeaveGuard from "@/components/settings/LeaveGuard.svelte";
  import Loaded from "@/components/settings/Loaded.svelte";
  import { t } from "@/i18n/index.svelte";
  import { apiGet, apiPut } from "@/services/api";
  import { errorText } from "@/services/api-errors";
  import Button from "@/ui/Button.svelte";
  import { inkOn } from "@/ui/contrast";
  import Field from "@/ui/Field.svelte";
  import FileDrop from "@/ui/FileDrop.svelte";
  import InkLine from "@/ui/InkLine.svelte";
  import { toast } from "@/ui/toast.svelte";

  /** The default of the server, see brandValues in internal/mail */
  const DEFAULT_COLOR = "#4F46E5";

  let form = $state({ company_name: "", logo_url: "", primary_color: DEFAULT_COLOR });
  let unchanged = $state("");
  let busy = $state(false);
  let problem = $state("");

  const dirty = $derived(!!unchanged && JSON.stringify(form) !== unchanged);
  // The colour may come from the API in another notation, which inkOn does not read
  const color = $derived(/^#([0-9a-f]{3}){1,2}$/i.test(form.primary_color) ? form.primary_color : DEFAULT_COLOR);
  const text = $derived(inkOn(color));

  async function load(): Promise<void> {
    const { branding } = (await apiGet("/settings/branding")).data;
    form = {
      company_name: branding?.company_name ?? "",
      logo_url: branding?.logo_url ?? "",
      primary_color: branding?.primary_color ?? DEFAULT_COLOR
    };
    unchanged = JSON.stringify(form);
  }

  function choose(file: File): void {
    // A dropped file is not checked against `accept`
    if (!file.type.startsWith("image/")) {
      toast(t("orgPrefs.notImage"), { keep: true });
      return;
    }
    const reader = new FileReader();
    reader.onload = () => (form.logo_url = String(reader.result));
    reader.readAsDataURL(file);
  }

  async function save(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    if (busy) {
      return;
    }
    busy = true;
    problem = "";
    const sent = JSON.stringify(form);
    try {
      await apiPut("/settings/branding", { branding: form });
      unchanged = sent;
      toast(t("common.saved"));
    } catch (error) {
      console.error("Failed to save the brand:", error);
      problem = errorText(error);
    } finally {
      busy = false;
    }
  }
</script>

<LeaveGuard {dirty} />

<Loaded {load}>
  <div class="two">
    <section>
      <form novalidate onsubmit={save}>
        <Field label={t("orgPrefs.companyName")} name="company" bind:value={form.company_name} />
        <div>
          <p class="label">{t("orgPrefs.logo")}</p>
          <FileDrop accept="image/*" label={t("orgPrefs.chooseImage")} onfile={choose} />
          {#if form.logo_url}
            <div class="logo">
              <img src={form.logo_url} alt={t("orgPrefs.logo")} />
              <Button kind="small" onclick={() => (form.logo_url = "")}>{t("orgPrefs.removeLogo")}</Button>
            </div>
          {/if}
        </div>
        <Field label={t("orgPrefs.color")} type="color" name="color" bind:value={form.primary_color} />
        {#if problem}
          <p class="problem" role="alert">{problem}</p>
        {/if}
        <div><Button type="submit" {busy}>{t("common.save")}</Button></div>
      </form>
    </section>

    <section>
      <h2>{t("orgPrefs.signerSees")}</h2>
      <div class="preview" style:background={color} style:color={text}>
        <p class="company">
          {#if form.logo_url}
            <img src={form.logo_url} alt="" />
          {/if}
          {form.company_name || "goSign"}
        </p>
        <p class="title">{t("orgPrefs.previewTitle")}</p>
        <div class="line">
          <InkLine
            steps={[
              { label: "Mira", state: "done" },
              { label: t("orgPrefs.you"), state: "next" }
            ]}
            size="row"
            label=""
          />
        </div>
        <span class="button" style:background={text} style:color={inkOn(text)}>{t("orgPrefs.previewButton")}</span>
      </div>
      <p class="note">{t(text === "#fff" ? "orgPrefs.textWhite" : "orgPrefs.textDark")}</p>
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
  .logo {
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
  .problem {
    font-weight: 600;
    color: var(--error);
  }
  .preview {
    display: grid;
    gap: 14px;
    padding: 16px 18px;
    border: 2px solid var(--ink);
    border-radius: 22px;
  }
  .company {
    display: flex;
    align-items: center;
    gap: 8px;
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  .company img {
    max-height: 26px;
  }
  .title {
    font: 800 44px/0.9 var(--font-display);
    overflow-wrap: anywhere;
  }
  .button {
    display: block;
    min-height: 44px;
    padding: 0 16px;
    border-radius: 22px;
    font: 800 23px/44px var(--font-display);
    text-align: center;
  }
  .note {
    margin-top: 8px;
    font-size: 13px;
    color: var(--text-2);
  }
</style>
