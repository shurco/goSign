<!-- What a direct address shows to who may not open it: who can give the access. -->
<script lang="ts">
  import type { Snippet } from "svelte";
  import { useCurrentUser } from "@/composables/useCurrentUser.svelte";
  import { t } from "@/i18n/index.svelte";

  interface Props {
    title: string;
    /** The right belongs to the server, not to a role in the organization */
    server?: boolean;
    /** Ways out */
    children: Snippet;
  }

  let { title, server = false, children }: Props = $props();

  const currentUser = useCurrentUser();
</script>

<div class="no-access">
  <h1>{title}</h1>
  <p>
    {server
      ? t("access.askServerAdmin")
      : t("access.askManager", { organization: currentUser.organization?.name ?? "" })}
  </p>
  <div class="ways">{@render children()}</div>
</div>

<style>
  .no-access {
    display: grid;
    justify-items: start;
    gap: 12px;
    padding: 26px var(--gutter);
  }
  h1 {
    margin: 0;
    font-size: 52px;
  }
  p {
    margin: 0;
  }
  .ways {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px 8px;
  }
</style>
