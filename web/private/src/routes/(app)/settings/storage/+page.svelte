<script lang="ts">
  import LeaveGuard from "@/components/settings/LeaveGuard.svelte";
  import { createDraft } from "@/components/settings/server-settings/draft.svelte";
  import Result, { type Outcome } from "@/components/settings/server-settings/Result.svelte";
  import ServerSettings from "@/components/settings/server-settings/ServerSettings.svelte";
  import { t } from "@/i18n/index.svelte";
  import { ApiError, apiPost, apiPut } from "@/services/api";
  import { errorText } from "@/services/api-errors";
  import Button from "@/ui/Button.svelte";
  import Choice from "@/ui/Choice.svelte";
  import Dialog from "@/ui/Dialog.svelte";
  import Field from "@/ui/Field.svelte";
  import { toast } from "@/ui/toast.svelte";

  const draft = createDraft({ provider: "local", bucket: "", region: "", endpoint: "", key_id: "", secret: "" });
  const form = draft.values;

  let loader = $state<ServerSettings>();
  let secretSaved = $state(false);
  let stored = { provider: "local", bucket: "", endpoint: "" };
  let warn = $state(false);
  let busy = $state<"" | "save" | "test">("");
  // It belongs to what was checked: a change of the form takes it away
  let result = $derived.by<Outcome | null>(() => {
    void JSON.stringify(form);
    return null;
  });

  function apply(saved: any): void {
    secretSaved = saved.secret_access_key_set;
    stored = { provider: saved.provider || "local", bucket: saved.bucket, endpoint: saved.endpoint };
    draft.reset({
      provider: stored.provider,
      bucket: saved.bucket,
      region: saved.region || "us-east-1",
      endpoint: saved.endpoint,
      key_id: "", // the server does not tell it
      secret: ""
    });
  }

  /** The form in the names of the API. Empty keys are left out: the saved ones stay. */
  function body() {
    if (form.provider !== "s3") {
      // The hidden fields of S3 stay as they are
      return { provider: form.provider };
    }
    return {
      provider: form.provider,
      bucket: form.bucket,
      region: form.region,
      endpoint: form.endpoint,
      ...(form.key_id && { access_key_id: form.key_id }),
      ...(form.secret && { secret_access_key: form.secret })
    };
  }

  /** New files would go to another place */
  function moves(): boolean {
    if (form.provider !== stored.provider) {
      return true;
    }
    return form.provider === "s3" && (form.bucket !== stored.bucket || form.endpoint !== stored.endpoint);
  }

  function submit(event: SubmitEvent): void {
    event.preventDefault();
    if (moves()) {
      warn = true;
    } else {
      void save();
    }
  }

  async function save(): Promise<void> {
    if (busy) {
      return;
    }
    busy = "save";
    result = null;
    try {
      await apiPut("/server/settings/storage", body());
      toast(t("common.saved"));
      await loader!.load();
    } catch (error) {
      result = { ok: false, text: errorText(error) };
    } finally {
      busy = "";
    }
  }

  /** With the code that S3 has answered */
  function failure(error: unknown): string {
    if (error instanceof ApiError && error.code === "storage_failed") {
      return `${errorText(error)} (${error.data.error})`;
    }
    return errorText(error);
  }

  async function check(): Promise<void> {
    if (busy) {
      return;
    }
    busy = "test";
    result = null;
    try {
      const { warning } = (await apiPost("/server/settings/storage/test", body())).data;
      const text = warning ? t("serverPrefs.storage.notDeleted", { reason: warning }) : t("serverPrefs.storage.passed");
      result = { ok: true, text };
    } catch (error) {
      result = { ok: false, text: failure(error) };
    } finally {
      busy = "";
    }
  }
</script>

<LeaveGuard dirty={draft.dirty} />

<ServerSettings bind:this={loader} group="storage" {apply}>
  <section>
    <h2>{t("serverPrefs.storage.where")}</h2>
    <form class="fields" onsubmit={submit}>
      <div>
        <Choice
          options={[
            { value: "local", label: t("serverPrefs.storage.local") },
            { value: "s3", label: "Amazon S3" }
          ]}
          bind:value={form.provider}
          label={t("serverPrefs.storage.where")}
        />
      </div>
      {#if form.provider === "s3"}
        <Field label="Bucket" name="bucket" autocomplete="off" required bind:value={form.bucket} />
        <Field
          label={t("serverPrefs.storage.region")}
          name="region"
          placeholder="us-east-1"
          required
          bind:value={form.region}
        />
        <Field
          label={t("serverPrefs.storage.endpoint")}
          type="url"
          name="endpoint"
          placeholder="https://minio.example.com"
          hint={t("serverPrefs.storage.endpointHint")}
          bind:value={form.endpoint}
        />
        <Field label="Access Key ID" name="key-id" autocomplete="off" saved={secretSaved} bind:value={form.key_id} />
        <Field
          label="Secret Access Key"
          type="password"
          name="secret"
          autocomplete="new-password"
          saved={secretSaved}
          hint={secretSaved ? t("serverPrefs.storage.keysHint") : ""}
          bind:value={form.secret}
        />
      {:else}
        <p class="note">{t("serverPrefs.storage.localNote")}</p>
      {/if}
      <p class="note">{t("serverPrefs.storage.testNote")}</p>
      <div class="actions">
        <Button type="submit" busy={busy === "save"}>{t("common.save")}</Button>
        <Button kind="small" busy={busy === "test"} onclick={check}>{t("serverPrefs.storage.test")}</Button>
      </div>
      <Result {result} />
    </form>
  </section>
</ServerSettings>

<Dialog
  bind:open={warn}
  title={t("serverPrefs.storage.moveTitle")}
  confirm={t("serverPrefs.storage.moveConfirm")}
  onconfirm={save}
>
  <p>{t("serverPrefs.storage.moveText")}</p>
</Dialog>
