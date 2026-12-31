<!--
  Asks before a page with unsaved input is left. One on a page, for all of its forms. A closed tab
  and a reload get the question of the browser.
-->
<script lang="ts">
  import { beforeNavigate, goto } from "$app/navigation";
  import { t } from "@/i18n/index.svelte";
  import Dialog from "@/ui/Dialog.svelte";

  let { dirty }: { dirty: boolean } = $props();

  /** Where the person wants to go, while the question is open */
  let target = $state<URL | null>(null);
  let leaving = false;

  beforeNavigate(({ from, to, willUnload, cancel }) => {
    // A link within the page leaves nothing. A session that has ended must reach the sign-in page.
    const stays = !!to && to.url.pathname === from?.url.pathname;
    if (!dirty || leaving || stays || to?.url.pathname.startsWith("/auth/")) {
      return;
    }
    cancel();
    if (!willUnload) {
      target = to?.url ?? null;
    }
  });

  async function leave(): Promise<void> {
    leaving = true;
    try {
      await goto(target!);
    } finally {
      leaving = false;
    }
  }
</script>

<Dialog
  bind:open={() => target !== null, (open) => open || (target = null)}
  title={t("prefs.leaveTitle")}
  confirm={t("prefs.leave")}
  danger
  onconfirm={leave}
>
  <p>{t("prefs.leaveText")}</p>
</Dialog>
