<!-- The first administrator of a new server, by the link from its log. -->
<script lang="ts">
  import { goto } from "$app/navigation";
  import AuthForm from "@/components/auth/AuthForm.svelte";
  import AuthScreen from "@/components/auth/AuthScreen.svelte";
  import { authErrorText } from "@/components/auth/errors";
  import { createForm, email, newPassword, required, sameAs } from "@/components/auth/form.svelte";
  import { t } from "@/i18n/index.svelte";
  import { ApiError, apiPost } from "@/services/api";
  import Button from "@/ui/Button.svelte";
  import Field from "@/ui/Field.svelte";
  import { startSession } from "@/utils/auth";
  import { takeFragment } from "@/utils/fragment";

  const token = takeFragment().get("token") ?? "";

  /** "used": the server has its administrator, or the link is not of this database */
  let view = $state<"form" | "nolink" | "used">(token ? "form" : "nolink");
  let busy = $state(false);
  let problem = $state("");

  const form = createForm({
    firstName: required("account.firstNameRequired"),
    lastName: required("account.lastNameRequired"),
    email,
    password: newPassword,
    confirmPassword: sameAs("password")
  });

  async function submit(event: SubmitEvent): Promise<void> {
    if (!(await form.submit(event)) || busy) {
      return;
    }
    busy = true;
    problem = "";
    try {
      await apiPost("/auth/setup", {
        token,
        email: form.values.email,
        password: form.values.password,
        first_name: form.values.firstName,
        last_name: form.values.lastName
      });
    } catch (error) {
      if (error instanceof ApiError && error.code === "token_invalid") {
        view = "used";
      } else {
        problem = authErrorText(error);
      }
      busy = false;
      return;
    }
    await signIn();
  }

  /** The account is there: a sign-in that fails leaves the person to the sign-in page */
  async function signIn(): Promise<void> {
    try {
      const { data } = await apiPost("/auth/signin", {
        email: form.values.email,
        password: form.values.password
      });
      startSession(data.access_token);
      await goto("/start");
    } catch (error) {
      console.error("Failed to sign in after the setup:", error);
      await goto("/auth/signin?redirect=/start");
    }
  }

  const screens = {
    form: { tone: "mint", title: "setup.admin.title", lead: "setup.admin.lead" },
    nolink: { tone: "red", title: "setup.nolink.title", lead: "setup.nolink.lead" },
    used: { tone: "lilac", title: "setup.used.title", lead: "setup.used.lead" }
  } as const;

  const steps = $derived(
    {
      form: undefined,
      nolink: [
        { label: t("setup.nolink.link"), state: "declined" as const },
        { label: t("setup.nolink.admin"), state: "waiting" as const }
      ],
      used: [
        { label: t("setup.nolink.admin"), state: "done" as const },
        { label: t("auth.signin"), state: "waiting" as const }
      ]
    }[view]
  );
</script>

<AuthScreen
  tone={screens[view].tone}
  title={t(screens[view].title)}
  large
  lead={t(screens[view].lead)}
  error={problem}
  {steps}
>
  {#if view === "form"}
    <AuthForm onsubmit={submit} action={t("setup.admin.action")} {busy}>
      <Field
        label={t("auth.firstName")}
        name="first-name"
        autocomplete="given-name"
        ink={form.good("firstName")}
        error={form.error("firstName")}
        bind:value={form.values.firstName}
        onblur={() => form.blur("firstName")}
      />
      <Field
        label={t("auth.lastName")}
        name="last-name"
        autocomplete="family-name"
        ink={form.good("lastName")}
        error={form.error("lastName")}
        bind:value={form.values.lastName}
        onblur={() => form.blur("lastName")}
      />
      <Field
        label={t("auth.email")}
        name="email"
        type="email"
        autocomplete="email"
        ink={form.good("email")}
        error={form.error("email")}
        bind:value={form.values.email}
        onblur={() => form.blur("email")}
      />
      <Field
        label={t("account.newPasswordLabel")}
        name="password"
        type="password"
        autocomplete="new-password"
        ink={form.good("password")}
        error={form.error("password")}
        bind:value={form.values.password}
        onblur={() => form.blur("password")}
      />
      <Field
        label={t("auth.confirmPassword")}
        name="confirm-password"
        type="password"
        autocomplete="new-password"
        ink={form.good("confirmPassword")}
        error={form.error("confirmPassword")}
        bind:value={form.values.confirmPassword}
        onblur={() => form.blur("confirmPassword")}
      />
    </AuthForm>
  {:else if view === "nolink"}
    <p><code>docker compose logs server</code></p>
    <p class="note">{t("setup.nolink.where")}</p>
  {/if}

  {#snippet footer()}
    {#if view === "used"}
      <Button href="/auth/signin">{t("auth.signin")}</Button>
    {/if}
  {/snippet}
</AuthScreen>

<style>
  p {
    margin: 0;
  }
  code {
    display: inline-block;
    max-width: 100%;
    padding: 10px 12px;
    border: 2px solid var(--ink);
    border-radius: 8px;
    background: var(--paper);
    color: var(--ink);
    overflow-wrap: anywhere;
  }
  .note {
    margin-top: 8px;
    font-size: 14px;
  }
</style>
