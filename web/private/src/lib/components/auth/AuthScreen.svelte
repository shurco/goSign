<script lang="ts">
  import type { Snippet } from "svelte";
  import Band, { type Tone } from "@/ui/Band.svelte";
  import InkLine from "@/ui/InkLine.svelte";
  import type { InkStep } from "@/ui/ink";

  interface Props {
    tone: Tone;
    title: string;
    /** For a title of more than a word or two */
    large?: boolean;
    lead?: string;
    /** Read aloud when it appears */
    status?: string;
    /** Read aloud at once */
    error?: string;
    /** Question and link at the top right */
    ask?: Snippet;
    /** Where the person is on the way, drawn as an ink line. The words above say the same. */
    steps?: InkStep[];
    /** The form */
    children?: Snippet;
    /** Buttons under it */
    footer?: Snippet;
  }

  let { tone, title, large = false, lead, status, error, ask, steps, children, footer }: Props = $props();

  const lastDone = $derived(steps?.findLastIndex((step) => step.state === "done"));
</script>

<svelte:head><title>{title} · Firmisto</title></svelte:head>

<Band {tone} class="ui">
  <main class="screen">
    <header>
      <b>Firmisto</b>
      {@render ask?.()}
    </header>
    <h1 class={{ large }}>{title}</h1>
    {#if lead}
      <p class="lead">{lead}</p>
    {/if}
    <!-- Both stay in the page: a region that appears together with its text is often not read aloud -->
    <p class="message" role="status">{status}</p>
    <p class="message" role="alert">{error}</p>

    <div class="bottom">
      {@render children?.()}
      {#if steps}
        <div class="line">
          <InkLine {steps} size="hero" fresh={lastDone} label="" />
        </div>
      {/if}
      {#if footer}
        <div class="footer">{@render footer()}</div>
      {/if}
    </div>
  </main>
</Band>

<style>
  .screen {
    display: flex;
    flex-direction: column;
    min-height: 100vh;
    min-height: 100dvh;
    padding: 14px 0 26px;
  }

  header {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0 14px;
    font: 600 22px/44px var(--font-display);
  }
  b {
    margin-right: auto;
    font-weight: 800;
    font-size: 28px;
  }
  header :global(.button.link) {
    font: 800 1em/44px var(--font-display);
  }
  /* On a phone the link stays and its question goes */
  @media (max-width: 640px) {
    header :global(span) {
      display: none;
    }
  }

  h1 {
    margin: 8px 0 0;
    font-size: clamp(76px, 19vw, 260px);
  }
  h1.large {
    font-size: clamp(56px, 12.5vw, 180px);
  }
  .lead {
    max-width: 46ch;
    margin: 12px 0 0;
    font-size: 18px;
    overflow-wrap: anywhere;
  }
  .message {
    max-width: 60ch;
    margin: 12px 0 0;
    font-weight: 600;
    font-size: 17px;
    overflow-wrap: anywhere;
  }
  .message:empty {
    margin: 0;
  }

  .bottom {
    margin-top: auto;
    padding-top: 20px;
  }
  /* The line runs from edge to edge */
  .line {
    margin-inline: calc(-1 * var(--gutter));
  }
  .footer {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px 14px;
    margin-top: 22px;
  }
</style>
