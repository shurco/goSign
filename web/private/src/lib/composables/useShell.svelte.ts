import type { Tone } from "@/ui/Band.svelte";

/** The main button of a screen: a link with `href`, a button with `onclick`. */
export interface ShellAction {
  label: string;
  /** Shorter text for a narrow window */
  short?: string;
  href?: string;
  onclick?: () => void;
}

/** What a screen asks of the shell around it. */
export interface ShellScreen {
  /** Colour of the band under the top bar, which takes the same */
  tone?: Tone;
  /** Not set: "Send document" on the screens of documents. Null: no button. */
  action?: ShellAction | null;
  /** On a phone it stands in place of the organization */
  back?: { href: string; label: string };
  /** False on a screen with its own bar of actions at the bottom */
  dock?: boolean;
  /** The screen takes the whole window: no top bar and no Dock */
  bare?: boolean;
}

const nothing = (): ShellScreen => ({});
let current = $state.raw(nothing);

/**
 * Set up the shell for the screen. Call it once while the component of the page starts. The function
 * is read again whenever something that it reads changes, and dropped when the page goes away.
 */
export function useShell(screen: () => ShellScreen): void {
  $effect(() => {
    current = screen;
    return () => {
      // The next page may have set its own already
      if (current === screen) {
        current = nothing;
      }
    };
  });
}

/** For the shell: what the screen on show asks for. */
export function shellScreen(): ShellScreen {
  return current();
}
