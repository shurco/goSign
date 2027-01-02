<!--
  The link to the source code of this build, which the license asks to offer to everybody who uses
  Firmisto over a network. The server writes the address and the version into every page.
-->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";

  const source = document.querySelector<HTMLMetaElement>('meta[name="firmisto-source"]');
</script>

{#if source}
  <span>
    <a href={source.content} target="_blank" rel="noopener noreferrer">{t("source.link")}</a>
    {source.dataset.version}
  </span>
{/if}

<style>
  a {
    text-decoration: underline;
  }
</style>
