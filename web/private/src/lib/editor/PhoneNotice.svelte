<!-- What a phone cannot do, said plainly -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import Band from "@/ui/Band.svelte";
  import Button from "@/ui/Button.svelte";
  import { toast, toastError } from "@/ui/toast.svelte";

  let { onsend }: { onsend: () => void } = $props();

  async function copyLink(): Promise<void> {
    try {
      await navigator.clipboard.writeText(location.href);
      toast(t("layout.linkCopied"));
    } catch (error) {
      toastError(error);
    }
  }
</script>

<Band tone="yellow">
  <div class="notice">
    <p>{t("layout.phone")}</p>
    <!-- A page over plain HTTP has no clipboard: there the address bar is the way -->
    {#if navigator.clipboard}
      <Button kind="link" onclick={copyLink}>{t("layout.copyLink")}</Button>
    {/if}
    <Button kind="small" onclick={onsend}>{t("shell.send")}</Button>
  </div>
</Band>

<style>
  .notice {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 16px;
    padding-block: 10px;
  }
  p {
    flex: 1 1 100%;
    margin: 0;
  }
</style>
