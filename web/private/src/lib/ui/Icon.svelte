<script lang="ts">
  interface Props {
    /** File name in lib/assets/svg without the extension */
    name: string;
    size?: number;
  }

  let { name, size = 24 }: Props = $props();
</script>

<svg width={size} height={size} aria-hidden="true">
  <use href="#icon-{name}" />
</svg>

<style>
  svg {
    display: block;
    flex: none;
  }
</style>
