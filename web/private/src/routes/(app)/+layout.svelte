<script lang="ts">
  import { onMount } from "svelte";
  import type { Snippet } from "svelte";
  import { page } from "$app/state";
  import GuestShell from "@/components/shell/GuestShell.svelte";
  import Shell from "@/components/shell/Shell.svelte";

  let { children }: { children?: Snippet } = $props();

  const hasSession = () => localStorage.getItem("access_token") !== null;
  let signedIn = $state(hasSession());

  // The load function lets nobody but a guest of /verify in without a session
  const guest = $derived(!signedIn && page.url.pathname === "/verify");

  onMount(() => {
    // Sent when a session ends, see utils/auth
    const look = () => (signedIn = hasSession());
    window.addEventListener("gosign:clear-admin-cache", look);
    return () => window.removeEventListener("gosign:clear-admin-cache", look);
  });
</script>

{#if guest}
  <GuestShell>
    {@render children?.()}
  </GuestShell>
{:else}
  <Shell>
    {@render children?.()}
  </Shell>
{/if}
