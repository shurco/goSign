<!--
  Around a page of the server settings. The form shows up only when the saved settings are here:
  before that it has only defaults, and saving would write them. The page calls load() again after
  a change.
-->
<script lang="ts">
  import type { Snippet } from "svelte";
  import Loaded from "@/components/settings/Loaded.svelte";
  import { apiGet } from "@/services/api";

  interface Props {
    group: "oidc" | "email" | "sms" | "storage" | "geolocation";
    /** Takes the saved settings of the group, after every load */
    apply: (saved: any) => void;
    children: Snippet;
  }

  let { group, apply, children }: Props = $props();

  let loader = $state<Loaded>();

  export async function load(): Promise<void> {
    await loader!.reload();
  }

  async function read(): Promise<void> {
    // The sign-in provider has an address of its own, the other groups come together
    const { data } = await apiGet(group === "oidc" ? "/server/settings/oidc" : "/server/settings");
    apply(group === "oidc" ? data : data[group]);
  }
</script>

<div class="server">
  <Loaded bind:this={loader} load={read} {children} />
</div>

<style>
  /* The same forms on every page of the server settings */
  .server :global(.fields) {
    display: grid;
    gap: 14px;
    max-width: 520px;
  }
  .server :global(.actions) {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px;
  }
  .server :global(.note) {
    margin: 0;
    max-width: 60ch;
    color: var(--text-2);
  }
</style>
