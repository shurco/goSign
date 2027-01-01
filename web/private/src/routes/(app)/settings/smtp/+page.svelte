<script lang="ts">
  import LeaveGuard from "@/components/settings/LeaveGuard.svelte";
  import SmtpSettings from "@/components/settings/SmtpSettings.svelte";

  let settings = $state<SmtpSettings>();
</script>

<LeaveGuard dirty={settings?.isDirty() ?? false} />

<SmtpSettings bind:this={settings} />
