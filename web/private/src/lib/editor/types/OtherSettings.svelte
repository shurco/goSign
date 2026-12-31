<!-- Picture, file and phone have only the common settings, with a word about them -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import type { Field } from "../form";

  let { field }: { field: Field } = $props();
</script>

{#if field.type === "phone" || field.type === "file"}
  <p>{t(field.type === "phone" ? "layout.phoneNote" : "layout.fileNote")}</p>
{/if}

<style>
  p {
    margin: 0;
    color: var(--ink-2);
  }
</style>
