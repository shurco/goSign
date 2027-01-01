<!-- The question before the ownership of the organization goes to another member. -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import type { OrganizationMember } from "@/models";
  import { apiPost } from "@/services/api";
  import { errorText } from "@/services/api-errors";
  import Dialog from "@/ui/Dialog.svelte";
  import { flush, toast } from "@/ui/toast.svelte";
  import { memberName } from "./people";

  interface Props {
    /** The new owner that is asked about, null while nothing is asked */
    member: OrganizationMember | null;
    ondone: () => Promise<unknown>;
  }

  let { member = $bindable(), ondone }: Props = $props();

  let error = $state("");
  const name = $derived(member ? memberName(member) : "");

  function close(): void {
    member = null;
    error = "";
  }

  async function transfer(): Promise<boolean> {
    error = "";
    // A removal that still waits would take the new owner away
    await flush();
    try {
      await apiPost("/members/transfer", { member_id: member!.id });
    } catch (failure) {
      console.error("Failed to transfer the ownership:", failure);
      error = errorText(failure);
      return false;
    }
    toast(t("access.transferred", { name }));
    await ondone();
    return true;
  }
</script>

<Dialog
  bind:open={() => member !== null, (open) => open || close()}
  title={t("access.transferTitle", { name })}
  confirm={t("access.transfer")}
  onconfirm={transfer}
>
  <p>{t("access.transferText", { name })}</p>
  <p class="error" role="alert">{error}</p>
</Dialog>

<style>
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
