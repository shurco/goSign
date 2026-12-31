<!--
  Leaving and deleting the organization. After either the token works nowhere, so the next request,
  on the page with the list, gets one for the personal organization and reloads the page.
-->
<script lang="ts">
  import { goto } from "$app/navigation";
  import { t } from "@/i18n/index.svelte";
  import { apiDelete } from "@/services/api";
  import { errorText } from "@/services/api-errors";
  import Button from "@/ui/Button.svelte";
  import Dialog from "@/ui/Dialog.svelte";
  import { flush } from "@/ui/toast.svelte";

  interface Props {
    organizationId: string;
    name: string;
    /** Own member id, absent if the reader may not leave: it is their personal organization */
    memberId?: string;
    deletable: boolean;
  }

  let { organizationId, name, memberId, deletable }: Props = $props();

  let asked = $state<"leave" | "delete">("leave");
  let open = $state(false);
  let error = $state("");

  function ask(what: "leave" | "delete"): void {
    asked = what;
    error = "";
    open = true;
  }

  async function quit(): Promise<boolean> {
    error = "";
    await flush();
    try {
      await apiDelete(asked === "leave" ? `/members/${memberId}` : `/organizations/${organizationId}`);
    } catch (failure) {
      console.error("Failed to quit the organization:", failure);
      error = errorText(failure);
      return false;
    }
    goto("/organizations");
    return true;
  }
</script>

{#if memberId || deletable}
  <div class="quit">
    {#if memberId}
      <Button kind="small" onclick={() => ask("leave")}>{t("teams.leave")}</Button>
    {/if}
    {#if deletable}
      <Button kind="small" onclick={() => ask("delete")}>{t("teams.delete")}</Button>
    {/if}
  </div>

  <Dialog
    bind:open
    title={t(asked === "leave" ? "teams.leaveTitle" : "teams.deleteTitle", { name })}
    confirm={t(asked === "leave" ? "teams.leave" : "teams.delete")}
    danger
    onconfirm={quit}
  >
    <p>{t(asked === "leave" ? "teams.leaveText" : "teams.deleteText")}</p>
    <p class="error" role="alert">{error}</p>
  </Dialog>
{/if}

<style>
  .quit {
    display: flex;
    flex-wrap: wrap;
    gap: 12px 8px;
    margin-top: 32px;
  }
  p {
    margin: 0;
  }
  .error {
    margin-top: 8px;
    font-weight: 600;
    color: var(--error);
  }
  .error:empty {
    margin: 0;
  }
</style>
