<!--
  Around the page of one section: the band with its name, the list of sections beside it on a wide
  window, and the look of headings in the content.
-->
<script lang="ts">
  import type { Snippet } from "svelte";
  import { page } from "$app/state";
  import { sectionHead } from "@/composables/useSectionHead.svelte";
  import { useShell } from "@/composables/useShell.svelte";
  import { t } from "@/i18n/index.svelte";
  import Band from "@/ui/Band.svelte";
  import type { SectionList } from "./sections";

  interface Props {
    groups: SectionList[];
    /** Id of the open section */
    current: string;
    children?: Snippet;
  }

  let { groups, current, children }: Props = $props();

  const TONES = { account: "lilac", org: "yellow", server: "mint" } as const;

  // A page inside the section can have a band of its own, see useSectionHead
  const head = $derived(sectionHead());
  const tone = $derived(
    head?.tone ?? TONES[groups.find((g) => g.items.some((item) => item.id === current))?.group ?? "account"]
  );
  const title = $derived(head?.title ?? t(`prefs.sections.${current}`));
  const back = $derived(head?.back ?? { href: "/settings", label: t("prefs.all") });

  /** "page" on the page of the link itself, "true" on a page inside it */
  function currentLink(href: string): "page" | "true" | undefined {
    if (page.url.pathname === href) {
      return "page";
    }
    return page.url.pathname.startsWith(`${href}/`) ? "true" : undefined;
  }

  useShell(() => ({ tone, action: null, back }));
</script>

<svelte:head><title>{title} · Firmisto</title></svelte:head>

<Band {tone}>
  <a class="all" href={back.href}><span class="arrow" aria-hidden="true">←</span>{back.label}</a>
  <h1>{title}</h1>
  {@render head?.content?.()}
</Band>

<div class="frame">
  <nav aria-label={t("prefs.nav")}>
    {#each groups as { group, items } (group)}
      <p>{t(`prefs.groups.${group}`)}</p>
      {#each items as item (item.id)}
        <a href={item.href} aria-current={currentLink(item.href)}>
          {t(`prefs.sections.${item.id}`)}
        </a>
      {/each}
    {/each}
  </nav>
  <div class="content">
    {@render children?.()}
  </div>
</div>

<style>
  h1 {
    padding-block: 4px 14px;
    font-size: 76px;
    overflow-wrap: anywhere;
  }
  .all {
    display: inline-block;
    font: 600 21px/44px var(--font-display);
    text-decoration: none;
  }

  .frame {
    display: grid;
    grid-template-columns: 206px minmax(0, 1fr);
    align-items: start;
  }
  nav {
    padding: 16px 0 24px var(--gutter);
  }
  nav p {
    margin: 14px 0 2px;
    font-size: 13px;
    color: var(--text-2);
  }
  nav p:first-child {
    margin-top: 0;
  }
  nav a {
    display: block;
    padding-block: 6px;
    font: 600 22px/1 var(--font-display);
    text-decoration: none;
    overflow-wrap: anywhere;
  }
  nav a[aria-current] {
    font-weight: 800;
    box-shadow: inset -5px 0 currentColor;
  }

  .content {
    box-sizing: border-box;
    max-width: 980px;
    min-width: 0;
    padding: 20px var(--gutter) 90px;
  }
  /* The same headings in every section */
  .content :global(h2) {
    margin-bottom: 10px;
    font-size: 32px;
  }
  .content :global(section + section) {
    margin-top: 32px;
  }

  @media (max-width: 767.98px) {
    h1 {
      padding-top: 10px;
      font-size: 52px;
    }
    /* The shell shows the way back, and the overview is the list of sections */
    .all,
    nav {
      display: none;
    }
    .frame {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
