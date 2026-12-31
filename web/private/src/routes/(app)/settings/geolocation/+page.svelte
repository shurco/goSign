<script lang="ts" module>
  // The key is deleted or waits for it. It lives outside of the page: the settings that are loaded
  // while the countdown runs, also after coming back to the page, still have the key.
  const deleted = $state({ key: false });
</script>

<script lang="ts">
  import LeaveGuard from "@/components/settings/LeaveGuard.svelte";
  import Result, { type Outcome } from "@/components/settings/server/Result.svelte";
  import ServerSettings from "@/components/settings/server/ServerSettings.svelte";
  import { d, t } from "@/i18n/index.svelte";
  import { ApiError, apiDelete, apiPost, apiPut } from "@/services/api";
  import { errorText } from "@/services/api-errors";
  import Band from "@/ui/Band.svelte";
  import Button from "@/ui/Button.svelte";
  import Field from "@/ui/Field.svelte";
  import { deferred, flush, toast } from "@/ui/toast.svelte";

  const SETTINGS = "/server/settings/geolocation";

  /** The part of the page an action belongs to: its result is shown there */
  type Part = "update" | "key" | "url";

  let loader = $state<ServerSettings>();
  let onServer = $state(false);
  const keySaved = $derived(onServer && !deleted.key);
  let savedUrl = $state("");
  let updatedAt = $state("");
  let source = $state("");

  let key = $state("");
  let url = $state("");
  let saving = $state(false);
  /** A download takes minutes, so it blocks only the other download */
  let downloading = $state<"" | Part>("");
  let results = $state<Partial<Record<Part, Outcome>>>({});

  const sourceName = $derived(
    t(
      `serverPrefs.geolocation.${source === "maxmind" ? "sourceMaxmind" : source === "url" ? "sourceUrl" : "sourceUnknown"}`
    )
  );

  function apply(saved: any): void {
    onServer = !!saved.maxmind_license_key_set;
    deleted.key &&= onServer;
    // A link that is being typed stays
    if (url.trim() === savedUrl) {
      url = saved.download_url ?? "";
    }
    savedUrl = saved.download_url ?? "";
    updatedAt = saved.last_updated_at ?? "";
    source = saved.last_updated_source ?? "";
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

  async function download(part: Part, from: { method: "maxmind" } | { method: "url"; url: string }): Promise<void> {
    if (downloading) {
      return;
    }
    downloading = part;
    delete results[part];
    try {
      await flush(); // a key whose deletion still waits must not be used
      await apiPost(`${SETTINGS}/download`, { ...from, force: true });
      results[part] = { ok: true, text: t("serverPrefs.geolocation.done") };
      await loader!.load();
    } catch (error) {
      results[part] = { ok: false, text: downloadFailure(error) };
    } finally {
      downloading = "";
    }
  }

  async function save(part: "key" | "url", body: Record<string, string>, done: () => void): Promise<void> {
    if (saving) {
      return;
    }
    saving = true;
    delete results[part];
    try {
      await flush(); // else the waiting deletion would take the new key with it
      await apiPut(SETTINGS, body);
      done();
      toast(t("common.saved"));
      await loader!.load();
    } catch (error) {
      results[part] = { ok: false, text: errorText(error) };
    } finally {
      saving = false;
    }
  }

  function saveKey(event: SubmitEvent): void {
    event.preventDefault();
    const typed = key.trim();
    void save("key", { download_method: "maxmind", ...(typed && { maxmind_license_key: typed }) }, () => {
      key = "";
      deleted.key &&= !typed;
    });
  }

  function saveUrl(event: SubmitEvent): void {
    event.preventDefault();
    const link = url.trim();
    // An empty link removes the saved one, and leaves the way of downloading alone
    void save("url", { download_url: link, ...(link && { download_method: "url" }) }, () => (url = link));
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

<LeaveGuard dirty={key !== "" || url.trim() !== savedUrl} />

<ServerSettings bind:this={loader} group="geolocation" {apply}>
  <section>
    <h2>{t("serverPrefs.geolocation.database")}</h2>
    <div class="fields">
      <Band tone={updatedAt ? "mint" : "yellow"}>
        <p class="state">
          {updatedAt
            ? t("serverPrefs.geolocation.updated", { date: d(updatedAt, "long"), source: sourceName })
            : t("serverPrefs.geolocation.never")}
        </p>
      </Band>
      <p class="note">{t("serverPrefs.geolocation.about")}</p>
      <p class="note">
        {keySaved || savedUrl ? t("serverPrefs.geolocation.takesMinutes") : t("serverPrefs.geolocation.noMethod")}
      </p>
      <div class="actions">
        <Button
          busy={downloading === "update"}
          disabled={(!keySaved && !savedUrl) || downloading === "url"}
          onclick={() => download("update", keySaved ? { method: "maxmind" } : { method: "url", url: savedUrl })}
        >
          {downloading === "update" ? t("serverPrefs.geolocation.downloading") : t("serverPrefs.geolocation.update")}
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

  <section>
    <h2>{t("serverPrefs.geolocation.urlHeading")}</h2>
    <form class="fields" onsubmit={saveUrl}>
      <Field
        label={t("serverPrefs.geolocation.url")}
        type="url"
        name="url"
        placeholder="https://example.com/GeoLite2-City.tar.gz"
        hint={t("serverPrefs.geolocation.urlHint")}
        bind:value={url}
      />
      <div class="actions">
        <Button type="submit" busy={saving}>{t("common.save")}</Button>
        <Button
          kind="small"
          busy={downloading === "url"}
          disabled={!url.trim() || downloading === "update"}
          onclick={() => download("url", { method: "url", url: url.trim() })}
        >
          {downloading === "url" ? t("serverPrefs.geolocation.downloading") : t("serverPrefs.geolocation.download")}
        </Button>
      </div>
      <Result result={results.url} />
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
