<!--
  Gate of the settings. A page is mounted, and so asks for its data, only when the profile is here
  and the role opens its section (see sections.ts). A new section needs its entry there.
-->
<script lang="ts">
  import type { Snippet } from "svelte";
  import { page } from "$app/state";
  import SectionFrame from "@/components/settings/SectionFrame.svelte";
  import { sections, shownSections } from "@/components/settings/sections";
  import { useCurrentUser } from "@/composables/useCurrentUser.svelte";
  import { t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";
  import { logout } from "@/utils/auth";

  let { children }: { children?: Snippet } = $props();

  const currentUser = useCurrentUser();

  // "" on the overview
  const current = $derived(page.url.pathname.split("/")[2] ?? "");
  const allowed = $derived(
    !!currentUser.profile &&
      (!current || sections(currentUser.profile).some((group) => group.items.some((item) => item.id === current)))
  );
</script>

<div class="settings ui">
  {#if !currentUser.profile}
    <div class="note">
      {#if currentUser.loadFailed}
        <p role="alert">{t("errors.loadFailed")}</p>
        <Button kind="small" onclick={currentUser.loadUserData}>{t("prefs.retry")}</Button>
        <Button kind="small" onclick={logout}>{t("prefs.signOut")}</Button>
      {:else}
        <p role="status">{t("common.loading")}</p>
      {/if}
    </div>
  {:else if !allowed}
    <div class="note">
      <h1>{t("prefs.noAccess")}</h1>
      <p>{t("prefs.noAccessText")}</p>
      <Button kind="small" href="/settings">{t("prefs.all")}</Button>
    </div>
  {:else if current}
    <SectionFrame groups={shownSections(currentUser.profile)} {current}>
      {@render children?.()}
    </SectionFrame>
  {:else}
    {@render children?.()}
  {/if}
</div>

<style>
  .settings {
    min-height: 100%;
  }
  .note {
    display: grid;
    justify-items: start;
    gap: 12px;
    padding: 26px var(--gutter);
  }
  .note h1 {
    font-size: 52px;
  }
  .note p {
    margin: 0;
  }
</style>
