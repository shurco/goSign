<!-- The deadline and the reminders that a new document of the organization starts with. -->
<script lang="ts">
  import { formatDays, parseDays, type DocumentDefaults } from "@/components/documents/reminders";
  import LeaveGuard from "@/components/settings/LeaveGuard.svelte";
  import Loaded from "@/components/settings/Loaded.svelte";
  import { createDraft } from "@/components/settings/server-settings/draft.svelte";
  import { t } from "@/i18n/index.svelte";
  import { apiGet, apiPut } from "@/services/api";
  import { errorText } from "@/services/api-errors";
  import Button from "@/ui/Button.svelte";
  import Field from "@/ui/Field.svelte";
  import { toast } from "@/ui/toast.svelte";

  const draft = createDraft({ expire: "", reminders: "" });
  const form = draft.values;

  let busy = $state(false);
  let tried = $state(false);
  let problem = $state("");

  const expireDays = $derived(/^\d+$/.test(form.expire.trim()) ? Number(form.expire) : -1);
  const expireWrong = $derived(expireDays < 0 || expireDays > 365);
  const days = $derived(parseDays(form.reminders));

  function apply({ expire_days, reminder_days }: DocumentDefaults): void {
    draft.reset({ expire: String(expire_days), reminders: formatDays(reminder_days) });
  }

  async function load(): Promise<void> {
    apply((await apiGet<DocumentDefaults>("/settings/documents")).data);
  }

  async function save(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    tried = true;
    if (busy || expireWrong || !days) {
      return;
    }
    busy = true;
    problem = "";
    try {
      apply((await apiPut("/settings/documents", { expire_days: expireDays, reminder_days: days })).data);
      toast(t("common.saved"));
    } catch (error) {
      problem = errorText(error);
    } finally {
      busy = false;
    }
  }
</script>

<LeaveGuard dirty={draft.dirty} />

<section>
  <h2 class="unseen">{t("prefs.sections.documents")}</h2>
  <p>{t("reminders.intro")}</p>
  <Loaded {load}>
    <form novalidate onsubmit={save}>
      <Field
        label={t("reminders.expireDays")}
        name="expire_days"
        inputmode="numeric"
        hint={t("reminders.expireHint")}
        error={tried && expireWrong ? t("reminders.expireError") : ""}
        bind:value={form.expire}
      />
      <Field
        label={t("reminders.field")}
        name="reminder_days"
        hint={t("reminders.fieldHint")}
        error={tried && !days ? t("reminders.fieldError") : ""}
        bind:value={form.reminders}
      />
      {#if problem}
        <p class="problem" role="alert">{problem}</p>
      {/if}
      <div><Button type="submit" {busy}>{t("common.save")}</Button></div>
    </form>
  </Loaded>
</section>

<style>
  form {
    display: grid;
    gap: 14px;
    max-width: 520px;
  }
  p {
    margin: 0 0 14px;
  }
  .problem {
    margin: 0;
    font-weight: 600;
    color: var(--error);
  }
</style>
