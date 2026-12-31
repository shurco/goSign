<script lang="ts">
  import type { Snippet } from "svelte";
  import type { HTMLAnchorAttributes, HTMLButtonAttributes } from "svelte/elements";

  interface Props extends Omit<HTMLButtonAttributes, "class" | "style" | "onclick"> {
    kind?: "main" | "small" | "link";
    /** The action is running: the button keeps the focus and does not answer to a second press */
    busy?: boolean;
    /** Makes it a link that looks like a button. `busy` and `disabled` do nothing then. */
    href?: string;
    target?: HTMLAnchorAttributes["target"];
    download?: HTMLAnchorAttributes["download"];
    onclick?: (event: MouseEvent) => void;
    children: Snippet;
  }

  let {
    kind = "main",
    busy = false,
    href,
    target,
    download,
    type = "button",
    onclick,
    children,
    ...rest
  }: Props = $props();

  function press(event: MouseEvent): void {
    if (busy) {
      event.preventDefault(); // also stops a form from being sent twice
      return;
    }
    onclick?.(event);
  }
</script>

{#if href}
  <a {...rest as HTMLAnchorAttributes} {href} {target} {download} class={["button", kind]} {onclick}>
    {@render children()}
  </a>
{:else}
  <button
    {...rest}
    {type}
    class={["button", kind]}
    aria-disabled={busy || undefined}
    aria-busy={busy || undefined}
    onclick={press}
  >
    {@render children()}
  </button>
{/if}

<style>
  .button {
    position: relative;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 8px;
    box-sizing: border-box;
    max-width: 100%;
    margin: 0;
    border: 0;
    text-align: center;
    text-decoration: none;
    cursor: pointer;
  }
  .main,
  .small {
    font-family: var(--font-display);
    font-weight: 800;
    line-height: 1;
  }

  .main {
    min-height: 50px;
    padding: 8px 24px;
    border-radius: 25px;
    font-size: 25px;
    color: var(--on-band-flip);
    background: var(--on-band);
  }

  .small {
    min-height: 36px;
    padding: 4px 14px;
    border: 2px solid var(--on-band);
    border-radius: 18px;
    font-size: 20px;
    color: var(--on-band);
    background: none;
  }
  /* The button is 36 px high, the place to press is 44 px */
  .small::after {
    content: "";
    position: absolute;
    inset: -6px 0;
  }

  /* Two classes: a rule for .link:hover of the old screens has the weight of one */
  .button.link {
    min-height: 44px;
    padding: 0;
    font: 600 1em/1.3 var(--font-text);
    color: var(--on-band);
    background: none;
    text-decoration: underline;
    text-underline-offset: 3px;
  }

  .button:disabled {
    opacity: 0.5;
    cursor: default;
  }
  .button[aria-busy] {
    opacity: 0.6;
    cursor: progress;
  }
</style>
