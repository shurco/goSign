<script lang="ts">
  import type { Snippet } from "svelte";
  import Shell from "@/components/shell/Shell.svelte";

  let { children }: { children?: Snippet } = $props();
</script>

<Shell>
  {@render children?.()}
</Shell>
