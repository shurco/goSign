<script lang="ts" module>
  // The key is deleted or waits for it. It lives outside of the page: the settings that are loaded
  // while the countdown runs, also after coming back to the page, still have the key.
  const deleted = $state({ key: false });
</script>

<script lang="ts">
  import LeaveGuard from "@/components/settings/LeaveGuard.svelte";
  import Result, { type Outcome } from "@/components/settings/server-settings/Result.svelte";
  import ServerSettings from "@/components/settings/server-settings/ServerSettings.svelte";
  import { d, t } from "@/i18n/index.svelte";
  import { ApiError, apiDelete, apiPost, apiPut } from "@/services/api";
  import { errorText } from "@/services/api-errors";
  import Band from "@/ui/Band.svelte";
  import Button from "@/ui/Button.svelte";
  import Field from "@/ui/Field.svelte";
  import { deferred, flush, toast } from "@/ui/toast.svelte";

  const SETTINGS = "/server/settings/geolocation";

  /** The part of the page an action belongs to: its result is shown there */
  type Part = "update" | "key";

  let loader = $state<ServerSettings>();
  let onServer = $state(false);
  const keySaved = $derived(onServer && !deleted.key);
  let updatedAt = $state("");

  let key = $state("");
  let saving = $state(false);
  /** A download takes minutes */
  let downloading = $state(false);
  let results = $state<Partial<Record<Part, Outcome>>>({});

  function apply(saved: any): void {
    onServer = !!saved.maxmind_license_key_set;
    deleted.key &&= onServer;
    updatedAt = saved.last_updated_at ?? "";
  }

  /** A status of its own tells more than the text of api.ts: the server has no codes for these */
  function downloadFailure(error: unknown): string {
    switch (error instanceof ApiError ? error.status : 0) {
      case 400:
        return t("serverPrefs.geolocation.failed");
      case 409:
        return t("serverPrefs.geolocation.running");
      case 503:
        return t("serverPrefs.geolocation.noWorker");
      default:
        return errorText(error);
    }
  }

  async function download(): Promise<void> {
    if (downloading) {
      return;
    }
    downloading = true;
    delete results.update;
    try {
      await flush(); // a key whose deletion still waits must not be used
      await apiPost(`${SETTINGS}/download`, { force: true });
      results.update = { ok: true, text: t("serverPrefs.geolocation.done") };
      await loader!.load();
    } catch (error) {
      results.update = { ok: false, text: downloadFailure(error) };
    } finally {
      downloading = false;
    }
  }

  async function save(licenseKey: string): Promise<void> {
    if (saving) {
      return;
    }
    saving = true;
    delete results.key;
    try {
      await flush(); // else the waiting deletion would take the new key with it
      await apiPut(SETTINGS, { maxmind_license_key: licenseKey });
      key = "";
      deleted.key = false;
      toast(t("common.saved"));
      await loader!.load();
    } catch (error) {
      results.key = { ok: false, text: errorText(error) };
    } finally {
      saving = false;
    }
  }

  function saveKey(event: SubmitEvent): void {
    event.preventDefault();
    // An empty field keeps the saved key
    const typed = key.trim();
    if (typed) {
      void save(typed);
    }
  }

  function deleteKey(): void {
    deferred({
      message: t("serverPrefs.geolocation.keyDeleted"),
      apply: () => (deleted.key = true),
      revert: () => (deleted.key = false),
      commit: (init) => apiDelete(`${SETTINGS}/maxmind-key`, init),
      sendOnHide: true // a secret must not outlive the tab
    });
  }
</script>

<LeaveGuard dirty={key !== ""} />

<ServerSettings bind:this={loader} group="geolocation" {apply}>
  <section>
    <h2>{t("serverPrefs.geolocation.database")}</h2>
    <div class="fields">
      <Band tone={updatedAt ? "mint" : "yellow"}>
        <p class="state">
          {updatedAt
            ? t("serverPrefs.geolocation.updated", { date: d(updatedAt, "long") })
            : t("serverPrefs.geolocation.never")}
        </p>
      </Band>
      <p class="note">{t("serverPrefs.geolocation.about")}</p>
      <p class="note">
        {keySaved ? t("serverPrefs.geolocation.takesMinutes") : t("serverPrefs.geolocation.noMethod")}
      </p>
      <div class="actions">
        <Button busy={downloading} disabled={!keySaved} onclick={download}>
          {downloading ? t("serverPrefs.geolocation.downloading") : t("serverPrefs.geolocation.update")}
        </Button>
      </div>
      <Result result={results.update} />
    </div>
  </section>

  <section>
    <h2>{t("serverPrefs.geolocation.keyHeading")}</h2>
    <form class="fields" onsubmit={saveKey}>
      {#if keySaved}
        <div class="actions">
          <p class="note">{t("serverPrefs.geolocation.keySaved")} <span aria-hidden="true">••••••••</span></p>
          <Button kind="small" onclick={deleteKey}>{t("serverPrefs.geolocation.deleteKey")}</Button>
        </div>
      {/if}
      <Field
        label={t("serverPrefs.geolocation.newKey")}
        type="password"
        name="key"
        autocomplete="new-password"
        required={!keySaved}
        saved={keySaved}
        bind:value={key}
      />
      <p class="note">
        <a href="https://www.maxmind.com/en/accounts/current/license-key" target="_blank" rel="noopener noreferrer">
          {t("serverPrefs.geolocation.getKey")}
        </a>
      </p>
      <div class="actions">
        <Button type="submit" busy={saving}>{t("common.save")}</Button>
      </div>
      <Result result={results.key} />
    </form>
  </section>
</ServerSettings>

<style>
  .state {
    margin: 0;
    padding-block: 12px;
    font-weight: 600;
  }
</style>
