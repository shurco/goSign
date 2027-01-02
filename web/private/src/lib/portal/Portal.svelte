<!-- The signing page of one link. -->
<script lang="ts">
  import { onMount, untrack } from "svelte";
  import { page } from "$app/state";
  import { getLocale, showLocale, t } from "@/i18n/index.svelte";
  import Band from "@/ui/Band.svelte";
  import Decline from "./Decline.svelte";
  import Ending from "./Ending.svelte";
  import { endingOf } from "./endings";
  import Failure from "./Failure.svelte";
  import Review from "./Review.svelte";
  import Button from "@/ui/Button.svelte";
  import DocumentPane from "./DocumentPane.svelte";
  import DocumentScreen from "./DocumentScreen.svelte";
  import type { PortalEvent } from "./events";
  import Identify from "./Identify.svelte";
  import Intro from "./Intro.svelte";
  import { setLetterhead } from "./Letterhead.svelte";
  import { codeOf } from "./requests";
  import { PortalState } from "./state.svelte";
  import PortalMenu from "./PortalMenu.svelte";
  import Question from "./Question.svelte";

  let { token, onevent }: { token: string; onevent?: (event: PortalEvent) => void } = $props();

  const portal = untrack(() => new PortalState(token, (event) => onevent?.(event)));
  const data = $derived(portal.data);
  const color = $derived(data?.brand?.color);
  setLetterhead(() => ({ name: data?.brand?.name, logo: portal.logo }));
  const sender = $derived(data?.sender.name || data?.sender.organization || "Firmisto");
  const ending = $derived.by(() => {
    if (portal.failure) {
      return codeOf(portal.failure) === "not_found" ? ("not_found" as const) : null;
    }
    return data ? endingOf(data) : null;
  });

  $effect(() => {
    if (ending === "expired") {
      untrack(() => portal.emit({ type: "expired" }));
    }
  });

  let root: HTMLElement;
  const framed = window.parent !== window;
  const withPane = $derived(
    !ending && !!data?.pages?.length && !["menu", "document"].includes(page.state.portal?.over ?? "")
  );

  onMount(() => {
    const before = getLocale();
    const observer = new ResizeObserver(() =>
      portal.emit({ type: "resize", height: Math.ceil(root.getBoundingClientRect().height) })
    );
    observer.observe(root);
    void portal.load();
    return () => {
      observer.disconnect();
      showLocale(before); // the language of this page does not follow into the cabinet
    };
  });

  $effect(() => portal.draft?.listen());
</script>

<svelte:head>
  <title>{data?.title ?? "Firmisto"}</title>
  <meta name="robots" content="noindex" />
</svelte:head>

{#snippet menu()}
  <Button
    kind="link"
    onclick={() => portal.go({ ...page.state.portal, step: portal.step?.key ?? "end", over: "menu" })}
  >
    {t("portal.menu.open")}
  </Button>
{/snippet}

<div
  class={["portal", { framed, split: withPane }]}
  data-branded={color ? "" : undefined}
  style:--brand={color}
  style:--brand-text={data?.brand?.text_color}
  bind:this={root}
>
  {#if withPane}
    <DocumentPane {portal} />
  {/if}
  <div class="flow">
    {#if portal.draft?.offline}
      <Band tone="yellow" role="status">{t("portal.offline")}</Band>
    {/if}

    {#if page.state.portal?.over === "menu"}
      <PortalMenu {portal} {sender} />
    {:else if ending}
      <Ending {portal} {ending} {sender} {menu} />
    {:else if portal.failure}
      <Failure {portal} {sender} {menu} />
    {:else if !data || !portal.step}
      <main class="ui" aria-busy="true">{t("common.loading")}</main>
    {:else if page.state.portal?.over === "document"}
      <DocumentScreen {portal} {sender} {menu} />
    {:else if page.state.portal?.over === "decline"}
      <Decline {portal} {sender} {menu} />
    {:else if portal.step.kind === "identify"}
      <Identify {portal} {sender} {menu} />
    {:else if portal.step.kind === "question"}
      {#key portal.step.key}
        <Question {portal} field={portal.step.field} {sender} {menu} />
      {/key}
    {:else if portal.step.kind === "review"}
      <Review {portal} {sender} {menu} />
    {:else}
      <Intro {portal} {sender} {menu} />
    {/if}
  </div>
</div>

<style>
  .flow {
    min-width: 0;
  }
  @media (min-width: 900px) {
    .split {
      display: grid;
      grid-template-columns: minmax(0, 1fr) minmax(400px, 480px);
    }
  }
  /* The colour of a brand is on the main button and on the line of signatures, on paper only:
     tokens.css makes the red screens paper for it */
  .portal[data-branded] :global(:is([data-tone="red"], [data-tone="plain"]) .button.main) {
    color: var(--brand-text);
    background: var(--brand);
  }
  .portal[data-branded] :global(:is([data-tone="red"], [data-tone="plain"]) .ink svg) {
    color: var(--brand);
  }
  /* Buttons of a signer are large, also in the windows */
  .portal :global(.button.link),
  .portal :global(.button.small),
  .portal :global(fieldset label) {
    min-height: 48px;
  }
  /* In a frame the height follows the content, which the outer page is told */
  .framed :global(.band.screen),
  .framed :global(.band.menu) {
    min-height: 560px;
  }
</style>
