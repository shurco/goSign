<!-- The colour of a signer, with a number when the colours repeat -->
<script lang="ts">
  import type { Form } from "./form";
  import { roleNumber, roleTone } from "./roles";

  let { form, roleId }: { form: Form; roleId: string } = $props();
  const number = $derived(roleNumber(form, roleId));
</script>

<span class={["dot", { numbered: number }]} data-tone={roleTone(form, roleId)} aria-hidden="true">{number}</span>

<style>
  .dot {
    display: inline-grid;
    flex: none;
    place-items: center;
    width: 12px;
    height: 12px;
    border-radius: 50%;
    background: var(--band);
    color: var(--text);
    font: 700 10px/1 var(--font-text);
  }
  .numbered {
    width: 18px;
    height: 18px;
  }
</style>
