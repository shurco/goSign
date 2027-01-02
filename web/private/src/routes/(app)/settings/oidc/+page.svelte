<script lang="ts">
  import LeaveGuard from "@/components/settings/LeaveGuard.svelte";
  import { createDraft } from "@/components/settings/server-settings/draft.svelte";
  import Result, { type Outcome } from "@/components/settings/server-settings/Result.svelte";
  import ServerSettings from "@/components/settings/server-settings/ServerSettings.svelte";
  import Switch from "@/components/settings/Switch.svelte";
  import { t } from "@/i18n/index.svelte";
  import type { UserOrganization } from "@/models";
  import { ApiError, apiGet, apiPost, apiPut } from "@/services/api";
  import { errorText } from "@/services/api-errors";
  import Button from "@/ui/Button.svelte";
  import Field from "@/ui/Field.svelte";
  import { toast } from "@/ui/toast.svelte";

  const draft = createDraft({
    issuer: "",
    client_id: "",
    client_secret: "",
    button_label: "",
    domains: "",
    auto_create: false,
    organization_id: "",
    default_role: "member",
    trust_email: false,
    password_login: true
  });
  const form = draft.values;

  let loader = $state<ServerSettings>();
  let secretSaved = $state(false);
  let redirectUrl = $state("");
  /** The organizations that the administrator may let people into */
  let organizations = $state<UserOrganization[]>([]);
  let busy = $state<"" | "save" | "test">("");
  let problem = $state<Outcome | null>(null);
  let tested = $state<Outcome | null>(null);
  /** Empty fields are told only after an attempt to save */
  let attempted = $state(false);

  function apply(saved: any): void {
    secretSaved = saved.client_secret_set;
    redirectUrl = saved.redirect_url;
    attempted = false;
    draft.reset({
      issuer: saved.issuer,
      client_id: saved.client_id,
      client_secret: "",
      button_label: saved.button_label,
      domains: saved.allowed_domains.join(", "),
      auto_create: saved.auto_create,
      organization_id: saved.organization_id,
      default_role: saved.default_role,
      trust_email: saved.trust_email,
      password_login: saved.password_login
    });
    void loadOrganizations();
  }

  async function loadOrganizations(): Promise<void> {
    try {
      const { data } = await apiGet<{ organizations: UserOrganization[] }>("/organizations");
      organizations = data.organizations.filter(({ role }) => role === "owner" || role === "admin");
    } catch (error) {
      problem = { ok: false, text: errorText(error) };
    }
  }

  const organizationOptions = $derived.by(() => {
    const own = organizations.map(({ id, name }) => ({ value: id, label: name }));
    // The saved one may be of another administrator of the server
    const other = form.organization_id && !own.some(({ value }) => value === form.organization_id);
    return [
      { value: "", label: "—" },
      ...own,
      ...(other ? [{ value: form.organization_id, label: t("oidc.otherOrganization") }] : [])
    ];
  });
  const roleOptions = $derived(
    ["member", "viewer", "admin"].map((role) => ({ value: role, label: t(`organizationMembers.${role}`) }))
  );

  /** An empty field that a provider needs */
  function missing(value: string, needed = !!form.issuer.trim()): string {
    return attempted && needed && !value.trim() ? t("oidc.required") : "";
  }

  async function save(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    if (busy) {
      return;
    }
    attempted = true;
    const empty = missing(form.client_id) || missing(form.button_label);
    if (empty || missing(form.organization_id, form.auto_create)) {
      return;
    }
    busy = "save";
    problem = null;
    try {
      const { domains, ...settings } = form;
      await apiPut("/server/settings/oidc", {
        ...settings,
        allowed_domains: domains.split(/[\s,]+/).filter(Boolean)
      });
      toast(t("common.saved"));
      await loader!.load();
    } catch (error) {
      problem = { ok: false, text: errorText(error) };
    } finally {
      busy = "";
    }
  }

  async function check(): Promise<void> {
    if (busy) {
      return;
    }
    busy = "test";
    tested = null;
    try {
      await apiPost("/server/settings/oidc/test", { issuer: form.issuer.trim() });
      tested = { ok: true, text: t("oidc.testOk") };
    } catch (error) {
      // With what the server has got from that address
      const reason = error instanceof ApiError ? error.data?.error : undefined;
      tested = { ok: false, text: [errorText(error), reason].filter(Boolean).join(" ") };
    } finally {
      busy = "";
    }
  }
</script>

<LeaveGuard dirty={draft.dirty} />

<ServerSettings bind:this={loader} group="oidc" {apply}>
  <form class="fields" novalidate onsubmit={save}>
    <h2>{t("oidc.provider")}</h2>
    <Field
      label={t("oidc.issuer")}
      type="url"
      name="issuer"
      autocomplete="off"
      spellcheck={false}
      hint={t("oidc.issuerHint")}
      bind:value={form.issuer}
    />
    <Field
      label={t("oidc.clientId")}
      name="client-id"
      autocomplete="off"
      spellcheck={false}
      bind:value={form.client_id}
      error={missing(form.client_id)}
    />
    <Field
      label={t("oidc.clientSecret")}
      type="password"
      name="client-secret"
      autocomplete="new-password"
      saved={secretSaved}
      bind:value={form.client_secret}
    />
    <div class="actions">
      <Button kind="small" busy={busy === "test"} onclick={check}>{t("oidc.test")}</Button>
    </div>
    <Result result={tested} />
    <p class="note">{t("oidc.redirect")}</p>
    <p class="address" translate="no">{redirectUrl}</p>

    <h2>{t("oidc.who")}</h2>
    <Field
      label={t("oidc.domains")}
      name="allowed-domains"
      autocomplete="off"
      spellcheck={false}
      hint={t("oidc.domainsHint")}
      bind:value={form.domains}
    />
    <Switch label={t("oidc.autoCreate")} visible bind:checked={form.auto_create} />
    <p class="note under">{t("oidc.autoCreateHint")}</p>
    <div class="pair">
      <Field
        label={t("oidc.organization")}
        type="select"
        name="organization"
        options={organizationOptions}
        bind:value={form.organization_id}
        error={missing(form.organization_id, form.auto_create)}
      />
      <Field
        label={t("oidc.role")}
        type="select"
        name="default-role"
        options={roleOptions}
        bind:value={form.default_role}
      />
    </div>
    <Switch label={t("oidc.trustEmail")} visible bind:checked={form.trust_email} />
    <p class="note under">{t("oidc.trustEmailHint")}</p>

    <h2>{t("oidc.buttonSection")}</h2>
    <Field
      label={t("oidc.buttonLabel")}
      name="button-label"
      autocomplete="off"
      maxlength={40}
      hint={t("oidc.buttonLabelHint", { label: form.button_label || "OIDC" })}
      bind:value={form.button_label}
      error={missing(form.button_label)}
    />
    <Switch label={t("oidc.passwordLogin")} visible bind:checked={form.password_login} />
    <p class="note under">{t("oidc.passwordLoginHint")}</p>

    <div class="actions">
      <Button type="submit" busy={busy === "save"}>{t("common.save")}</Button>
    </div>
    <Result result={problem} />
  </form>
</ServerSettings>

<style>
  /* The frame of the section spaces its sections, this form has headings only */
  h2:not(:first-child) {
    margin-top: 18px;
    padding-top: 18px;
    border-top: 2px solid var(--ink);
  }
  h2 {
    margin-bottom: 0;
  }
  /* Under the label of its switch: 48px of the switch and the 10px gap */
  p.note.under {
    margin: -14px 0 0 58px;
    font-size: 14px;
  }
  .address {
    margin: 0;
    font-family: ui-monospace, monospace;
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  .pair {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(200px, 1fr));
    gap: 14px;
  }
</style>
