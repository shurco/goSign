<script lang="ts">
  import { t } from "@/i18n/index.svelte";
  import ConfirmLink from "../ConfirmLink.svelte";
</script>

<ConfirmLink
  endpoint="/auth/verify-email"
  title={t("auth.verifyEmailTitle")}
  text={t("auth.verifyEmailText")}
  action={t("auth.verifyEmailAction")}
  doneTitle={t("account.verifiedTitle")}
  done={t("auth.verifyEmailDone")}
  again={t("account.signInForNewLink")}
  steps={(confirmed) => [
    { label: t("account.stepAccount"), state: "done" },
    { label: t("account.stepEmail"), state: confirmed ? "done" : "next" }
  ]}
/>
