<!-- The menu of the signer: the document, the refusal and the language. -->
<script lang="ts">
  import { onMount } from "svelte";
  import { replaceState } from "$app/navigation";
  import { page } from "$app/state";
  import { getLocale, showLocale, SUPPORTED_LOCALES, t, type Locale } from "@/i18n/index.svelte";
  import Band from "@/ui/Band.svelte";
  import Button from "@/ui/Button.svelte";
  import Letterhead from "./Letterhead.svelte";
  import DraftLink from "./DraftLink.svelte";
  import { keepLocale } from "./locale";
  import type { PortalState } from "./state.svelte";

  let { portal, sender }: { portal: PortalState; sender: string } = $props();

  const id = $props.id();

  /** The menu is an entry of the history: what it opens takes its place */
  function read(): void {
    portal.open();
    replaceState(location.hash, { portal: { ...page.state.portal!, over: "document" } });
  }

  const open = $derived(portal.data?.form && portal.data.me.state !== "signed" && portal.data.me.state !== "declined");

  function decline(): void {
    replaceState(location.hash, { portal: { ...page.state.portal!, over: "decline" } });
  }

  function choose(event: Event & { currentTarget: HTMLSelectElement }): void {
    const locale = event.currentTarget.value as Locale;
    keepLocale(portal.token, locale);
    showLocale(locale);
  }

  let root = $state<HTMLElement>();

  onMount(() => root?.querySelector("button")?.focus());
</script>

<svelte:window onkeydown={(event) => event.key === "Escape" && history.back()} />

<Band tone="ink" class="menu ui" role="dialog" aria-label={t("portal.menu.title")}>
  <header bind:this={root}>
    <Letterhead {sender} />
    <Button kind="link" onclick={() => history.back()}>{t("common.close")}</Button>
  </header>
  <nav aria-label={t("portal.menu.title")}>
    <!-- After signing or declining the ending covers the document, and the server refuses its draft -->
    {#if open}
      {#if portal.data?.pages?.length}
        <Button kind="link" onclick={read}>{t("portal.document.read")}</Button>
      {/if}
      <DraftLink {portal} />
      <Button kind="link" onclick={decline}>{t("portal.menu.decline")}</Button>
    {/if}
    <label for={id}>{t("portal.menu.language")}</label>
    <select {id} value={getLocale()} onchange={choose}>
      {#each Object.entries(SUPPORTED_LOCALES) as [value, name] (value)}
        <option {value} lang={value}>{name}</option>
      {/each}
    </select>
  </nav>
</Band>

<style>
  :global(.band.menu) {
    display: flex;
    flex-direction: column;
    justify-content: space-between;
    box-sizing: border-box;
    min-height: 100dvh;
    padding-bottom: max(24px, env(safe-area-inset-bottom));
    color: var(--text);
    background: var(--band);
  }
  header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
    min-height: 56px;
    font: 800 20px/1 var(--font-display);
  }
  nav {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 8px;
  }
  select {
    width: 100%;
    min-height: 48px;
    padding: 0 12px;
    border-radius: 10px;
    font: 400 16px/1.4 var(--font-text);
    color: var(--ink);
    background: var(--paper);
  }
</style>
