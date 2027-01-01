<script lang="ts">
  import { page } from "$app/state";
  import Portal from "@/portal/Portal.svelte";
</script>

{#key page.params.token}
  <Portal token={page.params.token ?? ""} />
{/key}
