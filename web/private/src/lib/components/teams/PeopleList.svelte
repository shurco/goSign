<!-- The frame of the rows of members and invitations, which look alike. -->
<script lang="ts">
  import type { Snippet } from "svelte";

  let { children }: { children: Snippet } = $props();
</script>

<ul>
  {@render children()}
</ul>

<style>
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  ul :global(.person) {
    display: grid;
    grid-template-columns: 110px minmax(0, 1fr) 176px 130px minmax(92px, auto);
    gap: 16px;
    align-items: center;
    min-height: 62px;
    padding-block: 8px;
    border-bottom: 1px solid var(--line);
    overflow-wrap: anywhere;
  }
  ul :global(b) {
    font-weight: 600;
  }
  ul :global(small) {
    display: block;
    font-size: 13px;
    color: var(--text-2);
  }
  ul :global(select) {
    width: 100%;
    min-height: 44px;
    padding: 0 8px;
    border: 2px solid var(--field-border);
    border-radius: 10px;
    font: inherit;
    color: var(--ink);
    background: var(--paper);
  }
  ul :global(.actions) {
    display: flex;
    flex-wrap: wrap;
    justify-content: flex-end;
    gap: 12px 6px;
  }

  @media (max-width: 767.98px) {
    ul :global(.person) {
      grid-template-columns: 64px minmax(0, 1fr);
      gap: 6px 12px;
    }
    ul :global(.person > :not(.line)) {
      grid-column: 2;
    }
    ul :global(.line) {
      grid-row: 1;
    }
    ul :global(select) {
      font-size: 16px;
    }
    ul :global(.actions) {
      justify-content: flex-start;
    }
  }
</style>
