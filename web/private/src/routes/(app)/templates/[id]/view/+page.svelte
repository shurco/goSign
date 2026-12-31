<script lang="ts">
  import { page } from "$app/state";
  import TemplateScreen from "@/editor/TemplateScreen.svelte";
  import TemplateView from "@/editor/TemplateView.svelte";
</script>

{#key page.params.id}
  <TemplateScreen id={page.params.id!}>
    {#snippet children(template)}
      <TemplateView {template} />
    {/snippet}
  </TemplateScreen>
{/key}
