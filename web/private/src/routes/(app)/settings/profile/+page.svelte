<script lang="ts">
  import { createForm, email, required } from "@/components/auth/form.svelte";
  import LeaveGuard from "@/components/settings/LeaveGuard.svelte";
  import { useCurrentUser } from "@/composables/useCurrentUser.svelte";
  import { getLocale, setLocale, SUPPORTED_LOCALES, t, type Locale } from "@/i18n/index.svelte";
  import type { Profile } from "@/models";
  import { apiPatch } from "@/services/api";
  import { errorText } from "@/services/api-errors";
  import Button from "@/ui/Button.svelte";
  import Choice from "@/ui/Choice.svelte";
  import Field from "@/ui/Field.svelte";
  import { toast, toastError } from "@/ui/toast.svelte";
  import EmailForm from "./EmailForm.svelte";

  type Name = "first_name" | "last_name";

  const currentUser = useCurrentUser();
  const saved = (name: Name): string => currentUser.userData?.[name] ?? "";

  // An account may come without a name, then it may stay without one. A name cannot be removed.
  const kept = (name: Name, message: string) => (value: string) => (value.trim() || !saved(name) ? "" : message);
  const names = createForm(
    {
      first_name: kept("first_name", "account.firstNameRequired"),
      last_name: kept("last_name", "account.lastNameRequired")
    },
    { first_name: saved("first_name"), last_name: saved("last_name") }
  );
  // Held here, not in EmailForm: the page asks about the unsaved input of both forms at once
  const emailForm = createForm({ new_email: email, password: required("account.passwordRequired") });

  const changed = $derived((["first_name", "last_name"] as const).filter((n) => names.values[n].trim() !== saved(n)));

  // A password manager fills the e-mail form with the present address and the password: not input
  const newEmail = $derived(emailForm.values.new_email.trim().toLowerCase());
  const emailTyped = $derived(newEmail !== "" && newEmail !== currentUser.userData?.email.toLowerCase());

  let busy = $state(false);
  let problem = $state("");

  async function saveName(event: SubmitEvent): Promise<void> {
    if (!(await names.submit(event)) || busy || !changed.length) {
      return;
    }
    busy = true;
    problem = "";
    try {
      const body = Object.fromEntries(changed.map((name) => [name, names.values[name].trim()]));
      currentUser.keep((await apiPatch<Profile>("/users/me", body)).data);
      toast(t("common.saved"));
    } catch (error) {
      problem = errorText(error);
    } finally {
      busy = false;
    }
  }

  /** The language changes at once; the server keeps it for emails and other devices */
  async function changeLocale(locale: Locale): Promise<void> {
    setLocale(locale);
    try {
      await apiPatch("/users/me", { locale });
    } catch (error) {
      toastError(error);
    }
  }

  const locales = Object.entries(SUPPORTED_LOCALES).map(([value, label]) => ({ value: value as Locale, label }));
</script>

<LeaveGuard dirty={changed.length > 0 || emailTyped} />

<section>
  <h2>{t("prefs.name")}</h2>
  <form novalidate onsubmit={saveName}>
    <Field
      label={t("auth.firstName")}
      name="first-name"
      autocomplete="given-name"
      maxlength={100}
      bind:value={names.values.first_name}
      error={names.error("first_name")}
      onblur={() => names.blur("first_name")}
    />
    <Field
      label={t("auth.lastName")}
      name="last-name"
      autocomplete="family-name"
      maxlength={100}
      bind:value={names.values.last_name}
      error={names.error("last_name")}
      onblur={() => names.blur("last_name")}
    />
    {#if problem}
      <p role="alert">{problem}</p>
    {/if}
    <div><Button type="submit" {busy}>{t("common.save")}</Button></div>
  </form>
</section>

<section>
  <h2>{t("prefs.language")}</h2>
  <Choice options={locales} bind:value={getLocale, changeLocale} label={t("prefs.language")} />
</section>

<section>
  <h2>{t("prefs.email")}</h2>
  <EmailForm form={emailForm} />
</section>

<style>
  form {
    display: grid;
    gap: 14px;
    max-width: 520px;
  }
  p {
    margin: 0;
    font-weight: 600;
    color: var(--error);
  }
</style>
