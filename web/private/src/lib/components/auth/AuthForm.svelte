<script lang="ts">
  import type { Snippet } from "svelte";
  import Button from "@/ui/Button.svelte";

  interface Props {
    /** Gets the event as it is: the handler stops the browser from sending the form */
    onsubmit: (event: SubmitEvent) => void;
    action: string;
    busy: boolean;
    /** The fields */
    children: Snippet;
  }

  let { onsubmit, action, busy, children }: Props = $props();
</script>

<!-- The page checks the fields and says what is wrong, not the bubbles of the browser -->
<form novalidate {onsubmit}>
  {@render children()}
  <div class="go">
    <Button type="submit" {busy}>{action}</Button>
  </div>
</form>

<style>
  form {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    align-items: start;
    gap: 18px 34px;
  }
  .go {
    display: grid;
    align-self: center;
  }

  @media (max-width: 640px) {
    form {
      grid-template-columns: minmax(0, 1fr);
      gap: 10px;
    }
    .go {
      margin-top: 8px;
    }
  }
</style>
