<!-- In the header: what has become of the changes, with what to do about it -->
<script lang="ts">
  import { getLocale, t } from "@/i18n/index.svelte";
  import type { Autosave } from "./autosave.svelte";
  import type { Form } from "./form";
  import { displayName } from "./naming";

  let { autosave, form }: { autosave: Autosave; form: Form } = $props();

  const time = $derived(
    autosave.savedAt
      ? new Date(autosave.savedAt).toLocaleTimeString(getLocale(), { hour: "2-digit", minute: "2-digit" })
      : ""
  );
  const refused = $derived(
    form.fields.filter((field) => autosave.refused.includes(field.id)).map((field) => displayName(field, form))
  );
  const text = $derived.by(() => {
    if (autosave.state === "saved") {
      return time ? t("layout.save.savedAt", { time }) : t("common.saved");
    }
    const reason = t(`layout.save.${autosave.state}`);
    return autosave.state === "invalid" && refused.length ? `${reason}: ${refused.join(", ")}` : reason;
  });
</script>

<span class="status" role="status">
  {text}
  {#if autosave.state === "expired"}
    <a href="/auth/signin?redirect={encodeURIComponent(location.pathname)}">{t("layout.save.signIn")}</a>
  {/if}
</span>

<style>
  .status {
    min-width: 0;
    max-width: 22em;
    font-size: 13px;
    line-height: 1.25;
  }
  a {
    color: inherit;
  }
</style>
