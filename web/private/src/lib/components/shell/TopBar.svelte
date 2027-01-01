<!--
  The bar above every screen of the application. A wide window shows the sections in it, a phone
  has them in the Dock and shows here the organization or the way back.
-->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";
  import type { ShellScreen, ShellAction } from "@/composables/useShell.svelte";

  interface Props {
    sections: readonly { href: string; label: string }[];
    /** `href` of the section that is open */
    current?: string;
    /** Absent until the server has told who the user is */
    organization?: string;
    inOrganizations: boolean;
    tone: NonNullable<ShellScreen["tone"]>;
    back?: ShellScreen["back"];
    action: ShellAction | null;
  }

  let { sections, current, organization, inOrganizations, tone, back, action }: Props = $props();
</script>

<header class="topbar ui" data-tone={tone}>
  {#if back}
    <a class="back" href={back.href}><span class="arrow" aria-hidden="true">←</span>{back.label}</a>
  {/if}
  <a class="brand" href="/documents">Firmisto</a>
  <nav class="sections" aria-label={t("shell.sections")}>
    {#each sections as section (section.href)}
      <a href={section.href} aria-current={section.href === current ? "page" : undefined}>{section.label}</a>
    {/each}
  </nav>
  {#if organization}
    <a
      class={["org", back && "covered"]}
      href="/organizations"
      aria-current={inOrganizations ? "page" : undefined}
      aria-label={t("shell.organization", { name: organization })}
    >
      <span>{organization}</span>
    </a>
  {/if}
  {#if action}
    <div class="action">
      <Button href={action.href} onclick={action.onclick}>
        <span class="wide">{action.label}</span>
        <span class="narrow">{action.short ?? action.label}</span>
      </Button>
    </div>
  {/if}
</header>

<style>
  .topbar {
    display: flex;
    flex: none;
    align-items: center;
    gap: 24px;
    height: 62px;
    padding-inline: max(var(--gutter), env(safe-area-inset-left)) max(var(--gutter), env(safe-area-inset-right));
    background: var(--band);
    transition: background 0.3s;
  }

  a {
    font: 600 23px/44px var(--font-display);
    white-space: nowrap;
    text-decoration: none;
  }
  a[aria-current] {
    font-weight: 800;
    box-shadow: inset 0 -4px currentColor;
  }

  .brand {
    font-weight: 800;
    font-size: 26px;
  }
  .sections {
    display: flex;
    gap: inherit;
  }

  /* The name of the organization gives way first */
  .org {
    display: flex;
    align-items: center;
    gap: 8px;
    min-width: 0;
    margin-left: auto;
  }
  .org::before {
    content: "";
    flex: none;
    width: 10px;
    height: 10px;
    border-radius: 50%;
    background: currentColor;
  }
  .org span,
  .back {
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .action {
    flex: none;
    margin-left: auto;
  }
  .org + .action {
    margin-left: 0;
  }

  .back,
  .narrow {
    display: none;
  }

  @media (max-width: 959.98px) {
    .topbar {
      gap: 12px;
      padding-inline: max(14px, env(safe-area-inset-left)) max(14px, env(safe-area-inset-right));
    }
    a {
      font-size: 20px;
    }
    .brand {
      font-size: 23px;
    }
    .action :global(.button) {
      padding-inline: 16px;
      font-size: 22px;
    }
    .wide {
      display: none;
    }
    .narrow {
      display: inline;
    }
  }

  @media (max-width: 767.98px) {
    .topbar {
      box-sizing: content-box;
      height: 52px;
      padding-top: env(safe-area-inset-top);
    }
    .brand,
    .sections,
    .org.covered {
      display: none;
    }
    .org {
      margin-left: 0;
    }
    .back {
      display: block;
      min-width: 0;
    }
    .org + .action {
      margin-left: auto;
    }
    .action :global(.button) {
      min-height: 44px;
      padding-block: 4px;
    }
  }
</style>
