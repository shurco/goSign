<script lang="ts">
  import type { Snippet } from "svelte";
  import RailSidebar from "@/components/layout/Sidebar.svelte";

  let { children }: { children?: Snippet } = $props();
</script>

<div class="app-shell">
  <RailSidebar />

  <main class="app-main">
    <div class="section-page">
      <div class="page">
        {@render children?.()}
      </div>
    </div>
  </main>
</div>
