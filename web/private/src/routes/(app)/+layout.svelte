<script lang="ts">
  import { onMount } from "svelte";
  import type { Snippet } from "svelte";
  import { page } from "$app/state";
  import GuestShell from "@/components/shell/GuestShell.svelte";
  import Shell from "@/components/shell/Shell.svelte";
  import { signedIn } from "@/utils/auth";

  let { children }: { children?: Snippet } = $props();

  let hasSession = $state(signedIn());

  // The load function lets nobody but a guest of /verify in without a session
  const guest = $derived(!hasSession && page.url.pathname === "/verify");

  onMount(() => {
    // Sent when a session ends, see utils/auth
    const look = () => (hasSession = signedIn());
    window.addEventListener("firmisto:clear-admin-cache", look);
    return () => window.removeEventListener("firmisto:clear-admin-cache", look);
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
