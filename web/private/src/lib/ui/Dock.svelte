<!-- The sections of the application at the bottom of a phone. Wider windows do not show it. -->
<script lang="ts">
  interface Props {
    items: readonly { href: string; label: string }[];
    /** `href` of the section that is open */
    current?: string;
    /** Read aloud, not shown */
    label: string;
  }

  let { items, current, label }: Props = $props();
</script>

<nav class="dock ui" data-tone="ink" aria-label={label}>
  {#each items as item (item.href)}
    <a href={item.href} aria-current={item.href === current ? "page" : undefined}>{item.label}</a>
  {/each}
</nav>

<style>
  .dock {
    display: none;
    flex: none;
    justify-content: space-between;
    gap: 6px;
    padding: 0 max(16px, env(safe-area-inset-right)) env(safe-area-inset-bottom) max(16px, env(safe-area-inset-left));
    background: var(--band);
  }

  a {
    min-width: 0;
    overflow: hidden;
    font: 600 clamp(19px, 5.9vw, 23px) / 60px var(--font-display);
    white-space: nowrap;
    text-overflow: ellipsis;
    text-decoration: none;
    opacity: 0.78;
  }
  a[aria-current] {
    font-weight: 800;
    opacity: 1;
    box-shadow: inset 0 5px var(--yellow);
  }
  a:focus-visible {
    outline-offset: -3px;
  }

  @media (max-width: 767.98px) {
    .dock {
      display: flex;
    }
  }
</style>
