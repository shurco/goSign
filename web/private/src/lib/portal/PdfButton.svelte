<!-- The finished PDF. The server makes it a little after the last signature. -->
<script lang="ts">
  import { onMount } from "svelte";
  import { t } from "@/i18n/index.svelte";
  import { errorText } from "@/services/api-errors";
  import Button from "@/ui/Button.svelte";
  import { codeOf, fetchPdf } from "./requests";
  import { saveFile } from "./save";
  import type { PortalState } from "./state.svelte";

  let { portal }: { portal: PortalState } = $props();

  /** Seconds between the questions while the file is being made */
  const WAITS = [2, 5, 10];

  let file = $state.raw<Blob | null>(null);
  let failure = $state.raw<unknown>(null);
  let asking = $state(true);
  let timer: ReturnType<typeof setTimeout> | undefined;

  async function ask(attempt = 0): Promise<void> {
    asking = true;
    failure = null;
    try {
      file = await fetchPdf(portal.token, "file");
    } catch (error) {
      if (codeOf(error) === "file_not_ready" && attempt < WAITS.length) {
        timer = setTimeout(() => void ask(attempt + 1), WAITS[attempt] * 1000);
        return;
      }
      failure = error;
    }
    asking = false;
  }

  onMount(() => {
    void ask();
    return () => clearTimeout(timer);
  });
</script>

{#if file}
  <Button onclick={() => saveFile(file!, portal.data!.title)}>{t("portal.end.getPdf")}</Button>
{:else if asking}
  <p role="status">{t("portal.end.preparing")}</p>
{:else}
  <p role="alert">{errorText(failure)}</p>
  <Button onclick={() => ask()}>{t("portal.end.checkAgain")}</Button>
{/if}
