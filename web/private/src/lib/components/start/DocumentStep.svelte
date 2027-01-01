<!-- The first document starts as in an empty cabinet: a PDF becomes a template and opens in the editor. -->
<script lang="ts">
  import { goto } from "$app/navigation";
  import { createStarter } from "@/components/documents/SampleBand.svelte";
  import { t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";
  import FileDrop from "@/ui/FileDrop.svelte";

  const starter = createStarter();
</script>

<FileDrop
  accept=".pdf,application/pdf"
  label={starter.busy ? t("docs.start.uploading") : t("docs.start.choose")}
  disabled={starter.busy !== ""}
  onfile={starter.upload}
/>
<p>{t("setup.document.text")}</p>
<div>
  <Button kind="link" onclick={() => goto("/documents")}>{t("setup.document.skip")}</Button>
</div>

<style>
  p {
    max-width: 62ch;
    margin: 0;
    font-size: 14px;
    color: var(--text-2);
  }
  div {
    text-align: right;
  }
</style>
