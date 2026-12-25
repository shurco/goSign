<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import ConfirmLink from "../ConfirmLink.svelte";
</script>

<ConfirmLink
  endpoint="/auth/change-email"
  title={t("auth.changeEmailTitle")}
  text={t("auth.changeEmailText")}
  action={t("auth.changeEmailAction")}
  done={t("auth.changeEmailDone")}
/>
