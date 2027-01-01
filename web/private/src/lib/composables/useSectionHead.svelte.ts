import type { Snippet } from "svelte";
import type { ShellScreen } from "@/composables/useShell.svelte";
import type { Tone } from "@/ui/Band.svelte";

/** What a page under a section of the settings puts into the band in place of the name of the section. */
export interface SectionHead {
  title: string;
  /** Not set: the colour of the section */
  tone?: Tone;
  /** Not set: back to all settings */
  back?: ShellScreen["back"];
  /** Under the name */
  content?: Snippet;
}

const nothing = (): SectionHead | null => null;
let current = $state.raw(nothing);

/** Like useShell: call it once while the component of the page starts. */
export function useSectionHead(head: () => SectionHead): void {
  $effect(() => {
    current = head;
    return () => {
      if (current === head) {
        current = nothing;
      }
    };
  });
}

/** For the frame of the settings. */
export function sectionHead(): SectionHead | null {
  return current();
}
