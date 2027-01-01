<!-- In place of a form that asks for the password of an account that has none: the way to a first one. -->
<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";
</script>

<p>{t("apiErrors.password_not_set")}</p>
<div><Button kind="link" href="/auth/password/forgot">{t("prefs.setPassword")}</Button></div>

<style>
  p {
    margin: 0 0 12px;
    max-width: 60ch;
  }
</style>
