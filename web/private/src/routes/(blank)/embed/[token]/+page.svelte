<!-- The signing page for the site of a customer. The server names the sites that may frame it. -->
<script lang="ts">
  import { page } from "$app/state";
  import { parentTeller } from "@/portal/events";
  import Portal from "@/portal/Portal.svelte";

  const tell = parentTeller();
</script>

{#key page.params.token}
  <Portal token={page.params.token ?? ""} onevent={tell} />
{/key}
