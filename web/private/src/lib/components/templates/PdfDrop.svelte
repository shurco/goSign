<!-- A PDF file can be dropped anywhere in the window while this is on the screen -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";

  interface Props {
    /** False: a dropped file is ignored, the browser does not open it either */
    enabled: boolean;
    onfile: (file: File) => void;
  }

  let { enabled, onfile }: Props = $props();

  let over = $state(false);

  const hasFiles = (event: DragEvent) => event.dataTransfer?.types.includes("Files") ?? false;

  function ondragover(event: DragEvent): void {
    if (hasFiles(event)) {
      event.preventDefault();
      over = enabled;
    }
  }

  function ondrop(event: DragEvent): void {
    if (!hasFiles(event)) {
      return;
    }
    event.preventDefault();
    over = false;
    const file = event.dataTransfer?.files[0];
    if (enabled && file) {
      onfile(file);
    }
  }
</script>

<svelte:window
  {ondragover}
  {ondrop}
  ondragleave={(event) => {
    // Nothing is entered: the file has left the window
    if (!event.relatedTarget) {
      over = false;
    }
  }}
/>

{#if over}
  <div class="overlay" data-tone="yellow">{t("library.dropHint")}</div>
{/if}

<style>
  .overlay {
    position: fixed;
    inset: 0;
    z-index: 50;
    display: grid;
    place-items: center;
    padding: var(--gutter);
    font: 800 clamp(40px, 6vw, 70px) / 1 var(--font-display);
    text-align: center;
    color: var(--text);
    background: color-mix(in srgb, var(--band) 95%, transparent);
    pointer-events: none;
  }
</style>
