<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import ConfirmLink from "../ConfirmLink.svelte";
</script>

<ConfirmLink
  endpoint="/auth/change-email"
  title={t("auth.changeEmailTitle")}
  text={t("auth.changeEmailText")}
  action={t("auth.changeEmailAction")}
  doneTitle={t("account.addressChangedTitle")}
  done={t("auth.changeEmailDone")}
  steps={(confirmed) => [{ label: t("account.stepAddress"), state: confirmed ? "done" : "next" }]}
/>
