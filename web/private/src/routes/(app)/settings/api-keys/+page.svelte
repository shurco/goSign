<script lang="ts">
  import { onMount } from "svelte";
  import { createForm, required } from "@/components/auth/form.svelte";
  import LeaveGuard from "@/components/settings/LeaveGuard.svelte";
  import Loaded from "@/components/settings/Loaded.svelte";
  import OneTimeSecret from "@/components/settings/OneTimeSecret.svelte";
  import ToggleRow from "@/components/settings/ToggleRow.svelte";
  import { isRemoved, onFailedRemoval, removeLater } from "@/components/teams/removals";
  import { d, t } from "@/i18n/index.svelte";
  import { apiPatch, apiPost } from "@/services/api";
  import { errorText } from "@/services/api-errors";
  import { loadAll, type ListPart } from "@/services/list";
  import Button from "@/ui/Button.svelte";
  import Choice from "@/ui/Choice.svelte";
  import Field from "@/ui/Field.svelte";
  import { toastError } from "@/ui/toast.svelte";

  /** What a key may do, the least first */
  const ROLES = ["viewer", "member", "admin"] as const;
  type Role = (typeof ROLES)[number];

  interface APIKey {
    id: string;
    name: string;
    role: Role;
    /** The last four characters of the key, empty for an old one */
    hint: string;
    enabled: boolean;
    last_used_at?: string;
    expires_at?: string;
  }

  /** The last second of a day like 2026-12-25 here, in Unix seconds: the list shows this day too. */
  const endOfDay = (date: string): number => new Date(`${date}T23:59:59`).getTime() / 1000;
  const past = (time: number | string): boolean => new Date(time).getTime() < Date.now();
  /** Today here, as a date field writes it */
  const today = new Date().toLocaleDateString("sv");

  const form = createForm({
    name: required("orgPrefs.keyNameRequired"),
    expires: (date) => {
      if (!date) return "";
      const end = endOfDay(date) * 1000;
      // A year of five digits gives no date: the key would be sent without an end
      if (!Number.isFinite(end)) return "orgPrefs.keyExpiresInvalid";
      return past(end) ? "orgPrefs.keyExpiresPast" : "";
    }
  });

  let loader: Loaded;
  let keys = $state<APIKey[]>([]);
  /** The access of the new key */
  let role = $state<Role>("viewer");
  let creating = $state(false);
  let busy = $state(false);
  let problem = $state("");
  /** The new key. Only the answer to its creation has it. */
  let created = $state("");

  const shown = $derived(keys.filter((key) => !isRemoved(key.id)));

  async function load(): Promise<void> {
    keys = (await loadAll<ListPart<APIKey>>("/settings/api")).items;
  }

  function close(): void {
    creating = false;
    problem = "";
    form.clear("name");
    form.clear("expires");
    role = "viewer";
  }

  async function create(event: SubmitEvent): Promise<void> {
    if (!(await form.submit(event)) || busy) {
      return;
    }
    busy = true;
    problem = "";
    try {
      const { name, expires } = form.values;
      const { data } = await apiPost<{ key: string }>("/settings/api", {
        name,
        role,
        expires_at: expires ? endOfDay(expires) : undefined
      });
      created = data.key;
      close();
      await loader.reload();
    } catch (error) {
      console.error("Failed to create the API key:", error);
      problem = errorText(error);
    } finally {
      busy = false;
    }
  }

  async function toggle(key: APIKey, enabled: boolean): Promise<void> {
    key.enabled = enabled;
    try {
      await apiPatch(`/settings/api/${key.id}`, { enabled });
    } catch (error) {
      console.error("Failed to switch the API key:", error);
      key.enabled = !enabled;
      toastError(error);
    }
  }

  function status({ enabled, expires_at }: APIKey): string {
    if (expires_at && past(expires_at)) {
      return t("orgPrefs.keyExpired");
    }
    return t(enabled ? "orgPrefs.keyActive" : "orgPrefs.keyDisabled");
  }

  onMount(() => onFailedRemoval(() => loader.reload()));
</script>

<LeaveGuard dirty={!!created || Object.values(form.values).some(Boolean)} />

<section>
  {#if created}
    <OneTimeSecret
      title={t("orgPrefs.keyTitle")}
      text={t("orgPrefs.keyText")}
      value={created}
      done={t("orgPrefs.keyDone")}
      ondone={() => (created = "")}
    />
  {/if}
  <Loaded bind:this={loader} {load}>
    <ul>
      {#each shown as key (key.id)}
        <ToggleRow name={key.name} status={status(key)} bind:enabled={() => key.enabled, (on) => toggle(key, on)}>
          {#if key.hint}<code>fm_live_…{key.hint}</code> ·{/if}
          {t(`organizationMembers.${key.role}`)} ·
          {key.last_used_at ? t("orgPrefs.lastUsed", { date: d(key.last_used_at) }) : t("orgPrefs.neverUsed")} ·
          {key.expires_at ? t("orgPrefs.validUntil", { date: d(key.expires_at) }) : t("orgPrefs.noExpiry")}
          {#snippet actions()}
            <Button
              kind="small"
              onclick={() => removeLater(key.id, `/settings/api/${key.id}`, t("orgPrefs.keyDeleted"))}
            >
              {t("common.delete")}
            </Button>
          {/snippet}
        </ToggleRow>
      {:else}
        <li>{t("orgPrefs.noKeys")}</li>
      {/each}
    </ul>
    {#if creating}
      <form novalidate onsubmit={create}>
        <Field
          label={t("orgPrefs.keyName")}
          name="name"
          autocomplete="off"
          placeholder={t("orgPrefs.keyNamePlaceholder")}
          bind:value={form.values.name}
          error={form.error("name")}
        />
        <div class="access">
          <span aria-hidden="true">{t("apiKeys.access")}</span>
          <Choice
            label={t("apiKeys.access")}
            options={ROLES.map((value) => ({ value, label: t(`organizationMembers.${value}`) }))}
            bind:value={role}
          />
          <p>{t(`apiKeys.can.${role}`)}</p>
        </div>
        <Field
          label={t("orgPrefs.keyExpires")}
          type="date"
          name="expires"
          min={today}
          max="9999-12-31"
          hint={t("orgPrefs.keyExpiresHint")}
          bind:value={form.values.expires}
          error={form.error("expires")}
        />
        {#if problem}
          <p role="alert">{problem}</p>
        {/if}
        <div class="actions">
          <Button type="submit" {busy}>{t("orgPrefs.create")}</Button>
          <Button kind="link" onclick={close}>{t("common.cancel")}</Button>
        </div>
      </form>
    {:else}
      <!-- A second new key would push away the one that is not saved yet -->
      <div class="add">
        <Button disabled={!!created} onclick={() => (creating = true)}>{t("orgPrefs.createKey")}</Button>
      </div>
    {/if}
  </Loaded>
</section>

<style>
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  form {
    display: grid;
    gap: 14px;
    max-width: 520px;
    margin-top: 20px;
  }
  .access {
    display: grid;
    gap: 6px;
    justify-items: start;
    font-weight: 600;
  }
  .access p {
    margin: 0;
    font-weight: 400;
  }
  .add {
    margin-top: 18px;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 20px;
  }
  [role="alert"] {
    margin: 0;
    font-weight: 600;
    color: var(--error);
  }
</style>
