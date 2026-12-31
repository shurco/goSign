<script lang="ts">
  import { onMount } from "svelte";
  import type { Snippet } from "svelte";
  import * as NProgress from "nprogress";
  import { beforeNavigate, afterNavigate, goto, onNavigate } from "$app/navigation";
  import { getLocale } from "@/i18n/index.svelte";
  import { sessionChanged, setAuthNavigate } from "@/utils/auth";
  import ToastBar from "@/ui/ToastBar.svelte";
  import "@/assets/app.css";
  import "@/ui/base.css";

  let { children }: { children?: Snippet } = $props();

  // Let auth utilities redirect via the SPA router instead of full reloads
  setAuthNavigate((path) => goto(path));

  beforeNavigate(({ complete }) => {
    NProgress.start();
    // A page may refuse to be left, then nothing comes after
    complete.catch(() => NProgress.done());
  });

  afterNavigate(() => {
    NProgress.done();
  });

  // A page sets its title in <svelte:head>. This keeps it from staying on a page without one.
  onNavigate(({ from, to }) => {
    if (from?.route.id !== to?.route.id) {
      document.title = "goSign";
    }
  });

  $effect(() => {
    document.documentElement.lang = getLocale();
  });

  onMount(() => {
    // Register the SVG sprite (client-only virtual module)
    import("virtual:svg-icons-register");
  });
</script>

<svelte:window
  onstorage={(event) => {
    if (sessionChanged(event)) {
      window.location.reload();
    }
  }}
/>

{@render children?.()}
<ToastBar />
