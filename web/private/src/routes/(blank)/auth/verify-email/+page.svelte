<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import ConfirmLink from "../ConfirmLink.svelte";
</script>

<ConfirmLink
  endpoint="/auth/verify-email"
  title={t("auth.verifyEmailTitle")}
  text={t("auth.verifyEmailText")}
  action={t("auth.verifyEmailAction")}
  done={t("auth.verifyEmailDone")}
/>
