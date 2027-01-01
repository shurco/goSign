<!-- Who may make an account without an invitation. -->
<script lang="ts">
  import LeaveGuard from "@/components/settings/LeaveGuard.svelte";
  import Loaded from "@/components/settings/Loaded.svelte";
  import Switch from "@/components/settings/Switch.svelte";
  import { t } from "@/i18n/index.svelte";
  import { apiGet, apiPut } from "@/services/api";
  import { errorText } from "@/services/api-errors";
  import Button from "@/ui/Button.svelte";
  import { toast } from "@/ui/toast.svelte";

  const PATH = "/server/settings/registration";

  let open = $state(false);
  let saved = $state(false);
  let busy = $state(false);
  let problem = $state("");

  async function load(): Promise<void> {
    const { data } = await apiGet<{ mode: string }>(PATH);
    open = saved = data.mode === "open";
  }

  async function save(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    if (busy) {
      return;
    }
    busy = true;
    problem = "";
    const sent = open;
    try {
      await apiPut(PATH, { mode: sent ? "open" : "invite" });
      saved = sent;
      toast(t("common.saved"));
    } catch (error) {
      console.error("Failed to save who can register:", error);
      problem = errorText(error);
    } finally {
      busy = false;
    }
  }
</script>

<LeaveGuard dirty={open !== saved} />

<Loaded {load}>
  <form onsubmit={save}>
    <Switch label={t("setup.registration.open")} visible bind:checked={open} />
    <p>{t(open ? "setup.registration.openText" : "setup.registration.closedText")}</p>
    {#if problem}
      <p class="problem" role="alert">{problem}</p>
    {/if}
    <div><Button type="submit" {busy}>{t("common.save")}</Button></div>
  </form>
</Loaded>

<style>
  form {
    display: grid;
    justify-items: start;
    gap: 14px;
    max-width: 520px;
  }
  p {
    margin: 0;
    max-width: 60ch;
    color: var(--text-2);
  }
  .problem {
    font-weight: 600;
    color: var(--error);
  }
</style>
