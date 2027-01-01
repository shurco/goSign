<!-- Around a screen for somebody who is not signed in: the name of the service, no sections. -->
<script lang="ts">
  import type { Snippet } from "svelte";
  import { shellScreen } from "@/composables/useShell.svelte";

  let { children }: { children?: Snippet } = $props();
</script>

<div class="guest">
  <header class="ui" data-tone={shellScreen().tone ?? "plain"}>Firmisto</header>
  <main>
    {@render children?.()}
  </main>
</div>

<style>
  .guest {
    display: flex;
    flex-direction: column;
    height: 100vh;
    height: 100dvh;
    background: var(--paper);
  }

  header {
    flex: none;
    padding: env(safe-area-inset-top) max(var(--gutter), env(safe-area-inset-right)) 0
      max(var(--gutter), env(safe-area-inset-left));
    font: 800 26px/62px var(--font-display);
    background: var(--band);
    transition: background 0.3s;
  }

  main {
    flex: 1;
    min-height: 0;
    overflow-x: hidden;
    overflow-y: auto;
  }
</style>
