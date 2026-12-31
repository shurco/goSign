<script lang="ts">
  import { page } from "$app/state";
  import type { PortalEvent } from "@/portal/events";
  import Portal from "@/portal/Portal.svelte";

  // A page that shows this one in a frame hears what happens. The events carry no values.
  function tell(event: PortalEvent): void {
    if (window.parent !== window) {
      window.parent.postMessage({ source: "gosign", ...event }, "*");
    }
  }
</script>

{#key page.params.token}
  <Portal token={page.params.token ?? ""} onevent={tell} />
{/key}
