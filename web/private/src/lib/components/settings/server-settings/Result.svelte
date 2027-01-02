<!-- What came of the last action: a save that was refused, a check, a download -->
<script lang="ts" module>
  export interface Outcome {
    ok: boolean;
    text: string;
  }
</script>

<script lang="ts">
  import Band from "@/ui/Band.svelte";

  let { result }: { result: Outcome | null | undefined } = $props();
</script>

{#if result}
  <Band tone={result.ok ? "mint" : "red"} role={result.ok ? "status" : "alert"}>
    <p>{result.text}</p>
  </Band>
{/if}

<style>
  p {
    margin: 0;
    padding-block: 12px;
    font-weight: 600;
    overflow-wrap: anywhere;
  }
</style>
