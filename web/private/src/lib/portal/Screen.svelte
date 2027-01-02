<!-- One screen of the signing page: who sends, the content, and the buttons below. -->
<script lang="ts">
  import { onMount, type Snippet } from "svelte";
  import SourceLink from "@/components/shell/SourceLink.svelte";
  import { t } from "@/i18n/index.svelte";
  import Band, { type Tone } from "@/ui/Band.svelte";
  import Letterhead from "./Letterhead.svelte";

  interface Props {
    tone: Tone;
    sender: string;
    /** "2 of 5", next to the menu */
    counter?: string;
    menu?: Snippet;
    footer?: Snippet;
    children: Snippet;
  }

  let { tone, sender, counter = "", menu, footer, children }: Props = $props();

  // A second tap of a double tap lands on the next screen: it does not count. To be tried on people.
  const SETTLE_MS = 600;
  const shownAt = Date.now();

  const counterId = $props.id();
  let main: HTMLElement;

  // A new screen starts where the signer types, else at its heading; read aloud with the step number
  onMount(() => {
    const heading = main.querySelector("h1");
    heading?.setAttribute("tabindex", "-1");
    const start = main.querySelector<HTMLElement>("[data-focus] input") ?? heading;
    if (start && counter) {
      const notes = start.getAttribute("aria-describedby") ?? "";
      start.setAttribute("aria-describedby", `${notes} ${counterId}`.trim());
    }
    start?.focus({ preventScroll: true });
    window.scrollTo?.(0, 0);
  });

  function guard(event: MouseEvent): void {
    if (Date.now() - shownAt < SETTLE_MS && (event.target as Element).closest("button, a")) {
      event.preventDefault();
      event.stopPropagation();
    }
  }
</script>

<Band {tone} class="screen ui" onclickcapture={guard}>
  <header>
    <Letterhead {sender} />
    {#if counter}<span id={counterId}>{counter}</span>{/if}
    {@render menu?.()}
  </header>
  <main bind:this={main}>
    {@render children()}
    <p class="via">{t("brandMark.via")} <SourceLink /></p>
  </main>
  {#if footer}
    <footer>{@render footer()}</footer>
  {/if}
</Band>

<style>
  :global(.band.screen) {
    display: flex;
    flex-direction: column;
    min-height: 100dvh;
    box-sizing: border-box;
    font-size: 16px;
    color: var(--text);
    background: var(--band);
    padding-inline: max(var(--gutter), env(safe-area-inset-left), env(safe-area-inset-right));
  }
  header {
    display: flex;
    align-items: center;
    gap: 16px;
    min-height: 56px;
    padding-top: env(safe-area-inset-top);
    font: 800 20px/1 var(--font-display);
  }
  main {
    display: flex;
    flex: 1;
    flex-direction: column;
    gap: 16px;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  main :global(h1) {
    font-size: clamp(40px, 13vw, 56px);
    hyphens: auto;
    overflow-wrap: anywhere;
  }
  main :global(h1:focus) {
    outline: none;
  }
  /* Nothing is smaller than 16 px here */
  main :global(.field),
  main :global(.field .note),
  main :global(.field .error),
  main :global(.ink .caption) {
    font-size: 16px;
  }
  main :global(p) {
    margin: 0;
  }
  .via {
    margin-top: auto;
    font-size: 13px;
  }
  footer {
    position: sticky;
    bottom: 0;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: flex-end;
    gap: 8px 20px;
    margin-inline: calc(-1 * var(--gutter));
    padding: 16px var(--gutter) max(20px, env(safe-area-inset-bottom));
    background: var(--band);
  }
  footer :global(.button.main) {
    flex: 1;
    min-height: 56px;
  }
  /* A small phone: the field to sign in has to be above the buttons, not behind them */
  @media (max-height: 700px) {
    header {
      min-height: 44px;
    }
    main {
      gap: 10px;
    }
    main :global(h1) {
      font-size: clamp(32px, 10vw, 48px);
    }
    footer {
      padding-top: 8px;
      padding-bottom: max(10px, env(safe-area-inset-bottom));
    }
  }
</style>
