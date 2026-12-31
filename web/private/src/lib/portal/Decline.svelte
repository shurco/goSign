<!-- The refusal: what follows is said before the button. -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";
  import TextField from "@/ui/Field.svelte";
  import type { Snippet } from "svelte";
  import Screen from "./Screen.svelte";
  import type { PortalState } from "./state.svelte";

  let { portal, sender, menu }: { portal: PortalState; sender: string; menu: Snippet } = $props();

  let reason = $state("");
</script>

<Screen tone="lilac" {sender} {menu}>
  <h1>{t("portal.decline.title")}</h1>
  <p>{t("portal.decline.consequence", { sender })}</p>
  <TextField
    label={t("portal.decline.reason")}
    type="textarea"
    maxlength={1000}
    placeholder={t("portal.decline.example")}
    bind:value={reason}
  />
  <p role="alert">{portal.submission.message}</p>
  {#snippet footer()}
    <Button kind="link" onclick={() => history.back()}>{t("portal.decline.return")}</Button>
    <Button busy={portal.submission.busy} onclick={() => portal.submission.decline(reason)}>
      {t("portal.decline.confirm")}
    </Button>
  {/snippet}
</Screen>
