<script lang="ts">
  import { onMount } from "svelte";
  import { ApiError, apiGet, apiPost, apiPut, refusalText } from "@/services/api";
  import { t } from "@/i18n/index.svelte";
  import FormControl from "@/components/ui/FormControl.svelte";
  import Input from "@/components/ui/Input.svelte";
  import Select from "@/components/ui/Select.svelte";
  import Button from "@/components/ui/Button.svelte";
  import SettingsForm, { type LoadState } from "../SettingsForm.svelte";

  let loadState = $state<LoadState>("loading");
  let testing = $state(false);
  let secretSaved = $state(false);
  let storageSettings = $state({
    provider: "local",
    bucket: "",
    region: "us-east-1",
    endpoint: "",
    access_key_id: "", // hidden: empty means the saved one
    secret_access_key: "" // write-only
  });

  onMount(async () => {
    await loadSettings();
  });

  async function loadSettings(): Promise<void> {
    try {
      const data = await apiGet("/server/settings");
      const settings = data.data || data;
      if (settings.storage) {
        storageSettings = {
          provider: settings.storage.provider || "local",
          bucket: settings.storage.bucket || "",
          region: settings.storage.region || "us-east-1",
          endpoint: settings.storage.endpoint || "",
          access_key_id: "",
          secret_access_key: ""
        };
        secretSaved = !!settings.storage.secret_access_key_set;
      }
      loadState = "loaded";
    } catch (error) {
      loadState = "failed";
      if (!window.location.pathname.includes("/auth/") && !window.location.pathname.includes("/signin")) {
        console.error("Failed to load settings:", error);
      }
    }
  }

  async function saveStorage(): Promise<void> {
    try {
      await apiPut("/server/settings/storage", storageSettings);
      await loadSettings();
      alert(t("settings.storageSaved"));
    } catch (error) {
      console.error("Failed to save storage settings:", error);
      alert(errorText(error, t("settings.storageSaveError")));
    }
  }

  async function testStorage(): Promise<void> {
    testing = true;
    try {
      const { warning } = (await apiPost("/server/settings/storage/test", storageSettings)).data;
      alert(warning ? t("settings.storageTestNotDeleted", { reason: warning }) : t("settings.storageTestPassed"));
    } catch (error) {
      console.error("Storage check failed:", error);
      alert(errorText(error, t("settings.storageTestFailed")));
    } finally {
      testing = false;
    }
  }

  function errorText(error: unknown, fallback: string): string {
    if (!(error instanceof ApiError)) {
      return fallback;
    }
    switch (error.code) {
      case "storage_secret_required":
        return t("settings.storageSecretRequired");
      case "storage_failed":
        return `${fallback} (${error.data.error})`;
      case "validation_failed":
        return `${fallback} (${error.message})`;
      default:
        return refusalText(error, fallback);
    }
  }
</script>

<SettingsForm {loadState}>
  <div class="space-y-4">
    <FormControl label={t("settings.storageProvider")}>
      <Select bind:value={storageSettings.provider}>
        <option value="local">{t("settings.localFilesystem")}</option>
        <option value="s3">{t("settings.amazonS3")}</option>
        <option value="gcs">{t("settings.googleCloudStorage")}</option>
        <option value="azure">{t("settings.azureBlobStorage")}</option>
      </Select>
    </FormControl>

    {#if storageSettings.provider === "s3"}
      <FormControl label={t("settings.s3Bucket")}>
        <Input bind:value={storageSettings.bucket} type="text" />
      </FormControl>

      <FormControl label={t("settings.region")}>
        <Input bind:value={storageSettings.region} type="text" placeholder="us-east-1" />
      </FormControl>

      <FormControl label={t("settings.storageEndpoint")} hint={t("settings.storageEndpointHint")}>
        <Input bind:value={storageSettings.endpoint} type="url" placeholder="https://minio.example.com" />
      </FormControl>

      <div class="grid grid-cols-2 gap-4">
        <FormControl label={t("settings.accessKeyId")}>
          <Input bind:value={storageSettings.access_key_id} type="text" />
        </FormControl>

        <FormControl label={t("settings.secretAccessKey")} hint={secretSaved ? t("settings.storageSecretSaved") : ""}>
          <Input bind:value={storageSettings.secret_access_key} type="password" />
        </FormControl>
      </div>
    {/if}

    <div class="flex justify-end gap-3 pt-4">
      {#if storageSettings.provider === "local" || storageSettings.provider === "s3"}
        <Button variant="ghost" disabled={testing} loading={testing} onclick={testStorage}>
          {t("settings.storageTest")}
        </Button>
      {/if}
      <Button variant="primary" onclick={saveStorage}>{t("common.save")}</Button>
    </div>
  </div>
</SettingsForm>
