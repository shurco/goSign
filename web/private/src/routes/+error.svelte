<script lang="ts">
  import { page } from "$app/state";
  import ErrorScreen from "@/components/shell/ErrorScreen.svelte";
</script>

<ErrorScreen status={page.status} />
