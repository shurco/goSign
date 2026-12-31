<!-- The document did not load: the reason and another try. -->
<script lang="ts">
  import type { Snippet } from "svelte";
  import { t } from "@/i18n/index.svelte";
  import { errorText } from "@/services/api-errors";
  import Button from "@/ui/Button.svelte";
  import Screen from "./Screen.svelte";
  import type { PortalState } from "./state.svelte";

  let { portal, sender, menu }: { portal: PortalState; sender: string; menu: Snippet } = $props();
</script>

<Screen tone="ink" {sender} {menu}>
  <h1>{t("portal.failed")}</h1>
  <p role="alert">{errorText(portal.failure)}</p>
  {#snippet footer()}
    <Button onclick={() => portal.load()}>{t("portal.tryAgain")}</Button>
  {/snippet}
</Screen>
