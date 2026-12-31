<script module lang="ts">
  // The files of lib/ui/icons as text, built into the app
  const files = import.meta.glob<string>("./icons/*.svg", { query: "?raw", import: "default", eager: true });
</script>

<script lang="ts">
  interface Props {
    /** File name in lib/ui/icons without the extension */
    name: string;
    size?: number;
  }

  let { name, size = 24 }: Props = $props();

  // Of two attributes with one name the parser takes the first, so these win over those of the file
  const markup = $derived(
    files[`./icons/${name}.svg`]?.replace(
      "<svg",
      `<svg class="ui-icon" width="${size}" height="${size}" aria-hidden="true"`
    )
  );
</script>

<!-- Files of the app, never text of a user -->
<!-- eslint-disable-next-line svelte/no-at-html-tags -->
{@html markup}

<style>
  :global(svg.ui-icon) {
    display: block;
    flex: none;
  }
</style>
