<!-- Writes at once what the editor would write by itself in a moment -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";
  import type { Autosave } from "./autosave.svelte";

  let { autosave }: { autosave: Autosave } = $props();

  const saved = $derived(!autosave.writing && autosave.state === "saved");
  const label = $derived(autosave.writing ? "layout.save.pending" : saved ? "common.saved" : "common.save");
</script>

<Button kind="small" disabled={autosave.writing || saved} onclick={autosave.save}>{t(label)}</Button>
