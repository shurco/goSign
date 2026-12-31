<!-- Writes at once what the editor would write by itself in a moment -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";
  import type { Autosave } from "./autosave.svelte";

  let { autosave }: { autosave: Autosave } = $props();

  // What has become of the changes is said by SaveStatus beside it, once
  const idle = $derived(autosave.writing || autosave.state === "saved");
</script>

<Button kind="small" disabled={idle} onclick={autosave.save}>{t("common.save")}</Button>
