<!-- The cabinet around a screen: the top bar, the content that scrolls and the Dock of a phone. -->
<script lang="ts">
  import { onMount } from "svelte";
  import type { Snippet } from "svelte";
  import { afterNavigate } from "$app/navigation";
  import { page } from "$app/state";
  import { t } from "@/i18n/index.svelte";
  import TopBar from "@/components/shell/TopBar.svelte";
  import Dock from "@/ui/Dock.svelte";
  import { useCurrentUser } from "@/composables/useCurrentUser.svelte";
  import { shellScreen } from "@/composables/useShell.svelte";

  let { children }: { children?: Snippet } = $props();

  const currentUser = useCurrentUser();
  let main: HTMLElement;

  onMount(() => {
    currentUser.loadUserData();
  });

  // The content scrolls, not the window, so the router does not move a new page to its top
  afterNavigate(({ from, to, type }) => {
    // The first page has no address before it: `from.url` is null there, whatever its type says.
    // An error thrown here stops the router, and every link loads the application again.
    if (type !== "enter" && from?.url.pathname !== to?.url.pathname) {
      main.scrollTop = 0;
    }
  });

  const sections = $derived([
    { href: "/documents", roots: ["/documents", "/submissions"], label: t("shell.documents") },
    { href: "/templates", roots: ["/templates"], label: t("shell.templates") },
    { href: "/verify", roots: ["/verify"], label: t("shell.verify"), short: t("shell.verifyShort") },
    { href: "/settings", roots: ["/settings"], label: t("shell.settings") }
  ]);

  const isUnder = (root: string): boolean => page.url.pathname === root || page.url.pathname.startsWith(`${root}/`);
  const current = $derived(sections.find((section) => section.roots.some(isUnder))?.href);
  const screen = $derived(shellScreen());

  // The old send page is /submissions: it has its own button and nowhere else to send from
  const send = $derived(
    current === "/documents" && page.url.pathname !== "/submissions" && currentUser.canCreate
      ? { label: t("shell.sendDocument"), short: t("shell.send"), href: "/submissions" }
      : null
  );
</script>

<div class="shell">
  <a class="skip ui" href="#content">{t("shell.skip")}</a>
  {#if !screen.bare}
    <TopBar
      {sections}
      {current}
      organization={currentUser.organization?.name}
      inOrganizations={isUnder("/organizations")}
      tone={screen.tone ?? "plain"}
      back={screen.back}
      action={screen.action === undefined ? send : screen.action}
    />
  {/if}

  <main bind:this={main} id="content" tabindex="-1">
    {@render children?.()}
  </main>

  {#if screen.dock !== false && !screen.bare}
    <Dock
      items={sections.map(({ href, label, short }) => ({ href, label: short ?? label }))}
      {current}
      label={t("shell.sections")}
    />
  {/if}
</div>

<style>
  .shell {
    display: flex;
    flex-direction: column;
    height: 100vh;
    height: 100dvh;
    background: var(--paper);
  }

  main {
    flex: 1;
    min-height: 0;
    overflow-x: hidden;
    overflow-y: auto;
  }
  /* It takes the focus only from the skip link */
  main:focus {
    outline: none;
    box-shadow: none;
  }

  /* A printed page has all of its sheets, not one screen of them */
  @media print {
    .shell {
      display: block;
      height: auto;
    }
    main {
      overflow: visible;
    }
    .skip {
      display: none;
    }
  }

  .skip {
    position: absolute;
    z-index: 10;
    top: -100px;
    left: 8px;
    padding: 10px 16px;
    font-weight: 600;
  }
  .skip:focus {
    top: max(8px, env(safe-area-inset-top));
  }
</style>
