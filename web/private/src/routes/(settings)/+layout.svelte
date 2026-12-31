<script lang="ts">
  import type { Snippet } from "svelte";
  import { t } from "@/i18n/index.svelte";
  import RailSidebar from "@/components/layout/Sidebar.svelte";
  import SectionNav from "@/components/layout/SectionNav.svelte";

  let { children }: { children?: Snippet } = $props();

  // Admin/Global settings tabs (only for admins)
  const adminTabs = $derived([
    { href: "/admin/settings/smtp", label: `${t("settings.email")} (${t("settings.smtp")})` },
    { href: "/admin/settings/sms", label: "SMS (Twilio)" },
    { href: "/admin/settings/geolocation", label: t("settings.geolocation") }
  ]);
</script>

<div class="app-shell">
  <RailSidebar />

  <main class="app-main">
    <SectionNav title={t("settings.adminSettings")} items={adminTabs} />
    <div class="section-page">
      <div class="page">
        {@render children?.()}
      </div>
    </div>
  </main>
</div>
