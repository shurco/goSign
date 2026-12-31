<!-- The unsigned PDF. The server gives it when it gives the pages: in the turn of the signer. -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import { errorText } from "@/services/api-errors";
  import Button from "@/ui/Button.svelte";
  import { fetchPdf } from "./requests";
  import { saveFile } from "./save";
  import type { PortalState } from "./state.svelte";

  let { portal }: { portal: PortalState } = $props();

  let busy = $state(false);
  let failure = $state("");

  async function download(): Promise<void> {
    busy = true;
    failure = "";
    try {
      await portal.draft?.save(); // a value of the sender can depend on an answer
      saveFile(await fetchPdf(portal.token, "document"), portal.data!.title);
    } catch (error) {
      failure = errorText(error);
    } finally {
      busy = false;
    }
  }
</script>

{#if portal.data?.pages?.length}
  <div>
    <Button kind="link" {busy} onclick={download}>{t("portal.document.download")}</Button>
    <p role="alert">{failure}</p>
  </div>
{/if}
