<!-- Under whose name the signer signs. -->
<script lang="ts">
  import type { Me } from "./types";

  let { me }: { me: Me } = $props();
</script>

{#if me.name || me.email}
  <p class="who">
    {#if me.name}<span>{me.name}</span>{/if}
    {#if me.email}<span>{me.email}</span>{/if}
  </p>
{/if}

<style>
  .who {
    display: flex;
    flex-wrap: wrap;
    gap: 0 12px;
    font-weight: 600;
  }
  span {
    min-width: 0;
    overflow-wrap: anywhere;
  }
</style>
