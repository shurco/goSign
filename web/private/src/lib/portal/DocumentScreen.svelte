<!-- The whole document on the page of the signer. -->
<script lang="ts">
  import type { Snippet } from "svelte";
  import { t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";
  import DocumentView from "./DocumentView.svelte";
  import DraftLink from "./DraftLink.svelte";
  import Screen from "./Screen.svelte";
  import type { PortalState } from "./state.svelte";

  let { portal, sender, menu }: { portal: PortalState; sender: string; menu: Snippet } = $props();
</script>

<Screen tone="plain" {sender} {menu}>
  <h1>{portal.data!.title}</h1>
  <DraftLink {portal} />
  <DocumentView {portal} current={portal.step?.key} />
  {#snippet footer()}
    <Button onclick={() => history.back()}>{t("portal.document.done")}</Button>
  {/snippet}
</Screen>
