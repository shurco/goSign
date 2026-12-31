<script lang="ts">
  interface Props {
    /** File name in lib/assets/svg without the extension */
    name: string;
    /** Only for an icon that stands without words */
    label?: string;
    size?: number;
  }

  let { name, label, size = 24 }: Props = $props();
</script>

<svg
  width={size}
  height={size}
  role={label ? "img" : undefined}
  aria-label={label}
  aria-hidden={label ? undefined : "true"}
>
  <use href="#icon-{name}" />
</svg>

<style>
  svg {
    display: block;
    flex: none;
  }
</style>
