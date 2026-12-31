<script lang="ts">
  import { page } from "$app/state";
  import TemplateScreen from "@/editor/TemplateScreen.svelte";
  import TemplateEditor from "@/editor/TemplateEditor.svelte";
</script>

{#key page.params.id}
  <TemplateScreen id={page.params.id!} editing>
    {#snippet children(template)}
      <TemplateEditor {template} />
    {/snippet}
  </TemplateScreen>
{/key}
