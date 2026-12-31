<!-- Who asks, what document it is, how much is asked, until when and what is kept. -->
<script lang="ts">
  import type { Snippet } from "svelte";
  import { getLocale, t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";
  import InkLine from "@/ui/InkLine.svelte";
  import type { PortalState } from "./state.svelte";
  import Screen from "./Screen.svelte";
  import { signerLine } from "./line";

  let { portal, sender, menu }: { portal: PortalState; sender: string; menu: Snippet } = $props();

  const data = $derived(portal.data!);
  const deadline = $derived(
    data.expires_at
      ? new Intl.DateTimeFormat(getLocale(), {
          day: "numeric",
          month: "long",
          timeZone: data.timezone || undefined
        }).format(new Date(data.expires_at))
      : ""
  );
</script>

<Screen tone="red" {sender} {menu}>
  <h1>{data.title}</h1>
  <p>{t("portal.intro.asks", { sender })}</p>
  {#if data.message}<p>{data.message}</p>{/if}
  <p>
    {t("portal.intro.questions", { count: portal.questions.length })}
    {#if deadline}{t("portal.intro.deadline", { date: deadline })}{/if}
  </p>
  <InkLine steps={signerLine(data.signers ?? [], t("portal.you"))} size="band" />
  {#snippet footer()}
    <p class="kept">{t("portal.intro.kept")}</p>
    <Button onclick={() => portal.start()}>{t("portal.intro.start")}</Button>
  {/snippet}
</Screen>

<style>
  .kept {
    flex-basis: 100%;
    margin: 0;
    font-size: 16px;
  }
</style>
