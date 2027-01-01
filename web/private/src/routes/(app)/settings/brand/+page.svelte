<script lang="ts">
  import BrandSettings from "@/components/settings/BrandSettings.svelte";
  import LeaveGuard from "@/components/settings/LeaveGuard.svelte";

  let settings = $state<BrandSettings>();
</script>

<LeaveGuard dirty={settings?.isDirty() ?? false} />

<BrandSettings bind:this={settings} />
