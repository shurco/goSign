<!-- The recovery codes that the server has just made. It does not show them again. -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";
  import { copyText } from "@/utils/copy";
  import { save } from "@/utils/file";

  let { codes, ondone }: { codes: string[]; ondone: () => void } = $props();

  function download(): void {
    save(new Blob([codes.join("\n") + "\n"], { type: "text/plain" }), "firmisto-recovery-codes.txt");
  }
</script>

<div class="codes">
  <h3>{t("twoFactor.codesTitle")}</h3>
  <p>{t("twoFactor.codesText")}</p>
  <ul>
    {#each codes as code (code)}
      <li><code>{code}</code></li>
    {/each}
  </ul>
  <div class="actions">
    <Button kind="small" onclick={() => copyText(codes.join("\n"))}>{t("twoFactor.copy")}</Button>
    <Button kind="small" onclick={download}>{t("twoFactor.download")}</Button>
    <Button onclick={ondone}>{t("twoFactor.done")}</Button>
  </div>
</div>

<style>
  .codes {
    display: grid;
    gap: 14px;
    max-width: 520px;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px;
  }
  p,
  h3 {
    margin: 0;
  }
  h3 {
    font-size: 22px;
  }
  code {
    font-family: ui-monospace, monospace;
    overflow-wrap: anywhere;
  }
  ul {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(140px, 1fr));
    gap: 6px 18px;
    margin: 0;
    padding: 0;
    list-style: none;
    font-size: 18px;
  }
</style>
