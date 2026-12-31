<!-- The signing page of one link. -->
<script lang="ts">
  import { onMount, untrack } from "svelte";
  import { page } from "$app/state";
  import { getLocale, showLocale, t } from "@/i18n/index.svelte";
  import { errorText } from "@/services/api-errors";
  import { ApiError } from "@/services/api";
  import Band from "@/ui/Band.svelte";
  import Button from "@/ui/Button.svelte";
  import DocumentScreen from "./DocumentScreen.svelte";
  import { createEvents, type PortalEvent } from "./events";
  import Identify from "./Identify.svelte";
  import Intro from "./Intro.svelte";
  import { PortalState } from "./state.svelte";
  import PortalMenu from "./PortalMenu.svelte";
  import Question from "./Question.svelte";

  let { token, onevent }: { token: string; onevent?: (event: PortalEvent) => void } = $props();

  const portal = untrack(() => new PortalState(token, createEvents(onevent)));
  const data = $derived(portal.data);
  const sender = $derived(data?.sender.name || data?.sender.organization || "");

  onMount(() => {
    const before = getLocale();
    void portal.load();
    return () => showLocale(before); // the language of this page does not follow into the cabinet
  });

  $effect(() => portal.draft?.listen());
</script>

<svelte:head>
  <title>{data?.title ?? "goSign"}</title>
  <meta name="robots" content="noindex" />
</svelte:head>

{#snippet menu()}
  <Button
    kind="link"
    onclick={() => portal.go({ ...page.state.portal, step: portal.step?.key ?? "intro", over: "menu" })}
  >
    {t("portal.menu.open")}
  </Button>
{/snippet}

{#if portal.draft?.offline}
  <Band tone="yellow" role="status">{t("portal.offline")}</Band>
{/if}

{#if portal.failure}
  <main class="ui">
    <p role="alert">{errorText(new ApiError(0, "", portal.failure))}</p>
  </main>
{:else if !data || !portal.step}
  <main class="ui" aria-busy="true">{t("common.loading")}</main>
{:else if page.state.portal?.over === "menu"}
  <PortalMenu {portal} {sender} />
{:else if page.state.portal?.over === "document"}
  <DocumentScreen {portal} {sender} {menu} />
{:else if portal.step.kind === "identify"}
  <Identify {portal} {sender} {menu} />
{:else if portal.step.kind === "question"}
  {#key portal.step.key}
    <Question {portal} field={portal.step.field} {sender} {menu} />
  {/key}
{:else}
  <Intro {portal} {sender} {menu} />
{/if}
