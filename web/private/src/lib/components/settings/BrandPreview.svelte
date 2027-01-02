<!-- The signing page and an email with the brand, as they are typed and before they are saved. -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import type { BrandSettings } from "@/models";
  import { inkOn } from "@/ui/contrast";
  import InkLine from "@/ui/InkLine.svelte";

  interface Props {
    brand: BrandSettings;
    /** Stands in for an empty name */
    organization: string;
    /** A data URL, "" without a logo */
    logo: string;
  }

  let { brand, organization, logo }: Props = $props();

  const name = $derived(brand.name.trim() || organization);
  // Without a colour of its own the brand keeps those of Firmisto
  const button = $derived(brand.color || "var(--ink)");
  const buttonText = $derived(brand.color ? inkOn(brand.color) : "var(--paper)");
</script>

{#snippet mark()}
  {#if logo}
    <img src={logo} alt={name} />
  {:else}
    {name}
  {/if}
{/snippet}

<h3>{t("brand.signingPage")}</h3>
<div class="sheet" data-preview="page">
  <p class="company">{@render mark()}</p>
  <p class="title">{t("orgPrefs.previewTitle")}</p>
  <div style:color={brand.color || null}>
    <InkLine
      steps={[
        { label: "Mira", state: "done" },
        { label: t("orgPrefs.you"), state: "next" }
      ]}
      size="row"
      label=""
    />
  </div>
  <span class="button" style:background={button} style:color={buttonText}>{t("orgPrefs.previewButton")}</span>
</div>

<h3>{t("brand.email")}</h3>
<div class="sheet" data-preview="email">
  <p class="head">{t("brand.from", { name: brand.sender_name.trim() || name })}</p>
  {#if brand.reply_to.trim()}
    <p class="head">{t("brand.replyLine", { address: brand.reply_to.trim() })}</p>
  {/if}
  <p class="company top" style:border-color={button}>{@render mark()}</p>
  <p>{t("brand.emailText")}</p>
  <span class="button" style:background={button} style:color={buttonText}>{t("orgPrefs.previewButton")}</span>
  <p class="foot">{brand.email_footer.trim() || t("brand.emailFooter", { name })}</p>
</div>

<style>
  h3 {
    margin: 14px 0 6px;
    font-size: 15px;
    font-weight: 600;
  }
  p {
    margin: 0;
    overflow-wrap: anywhere;
  }
  .sheet {
    display: grid;
    gap: 14px;
    padding: 16px 18px;
    border: 2px solid var(--ink);
    border-radius: 22px;
    color: var(--ink);
    background: var(--paper);
  }
  .company {
    font-weight: 600;
  }
  .top {
    padding-bottom: 10px;
    border-bottom: 2px solid;
  }
  img {
    display: block;
    max-width: 100%;
    max-height: 40px;
    object-fit: contain;
  }
  .title {
    font: 800 44px/0.9 var(--font-display);
  }
  .button {
    display: block;
    min-height: 44px;
    padding: 0 16px;
    border-radius: 22px;
    font: 800 23px/44px var(--font-display);
    text-align: center;
  }
  .head,
  .foot {
    font-size: 13px;
    color: var(--ink-2);
  }
  .foot {
    white-space: pre-line;
  }
</style>
