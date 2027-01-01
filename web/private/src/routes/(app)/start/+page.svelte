<!-- What to set up after the first start. Every step can be skipped, the state is that of the server. -->
<script lang="ts">
  import { tick, untrack } from "svelte";
  import BrandSettings from "@/components/settings/BrandSettings.svelte";
  import LeaveGuard from "@/components/settings/LeaveGuard.svelte";
  import SmtpSettings from "@/components/settings/SmtpSettings.svelte";
  import NoAccess from "@/components/shell/NoAccess.svelte";
  import AddressStep from "@/components/start/AddressStep.svelte";
  import DocumentStep from "@/components/start/DocumentStep.svelte";
  import ServerStatus from "@/components/start/ServerStatus.svelte";
  import StepRow from "@/components/start/StepRow.svelte";
  import {
    LOADERS,
    SOURCE,
    stepState,
    stepsFor,
    type Answers,
    type Facts,
    type StepId
  } from "@/components/start/steps";
  import InviteForm from "@/components/teams/InviteForm.svelte";
  import { invitableRoles } from "@/components/teams/rights";
  import { useCurrentUser } from "@/composables/useCurrentUser.svelte";
  import { useShell } from "@/composables/useShell.svelte";
  import { t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";
  import { can } from "@/utils/can";

  const currentUser = useCurrentUser();

  const allowed = $derived(can("server.manage"));
  const steps = $derived(currentUser.profile ? stepsFor(currentUser.profile) : []);

  const answers = $state<Answers>({});
  /** The open step, "" when all are closed */
  let open = $state<StepId | "">("");
  /** A step stays on the page once it was open, so that what is typed in it is not lost */
  const opened = $state<Partial<Record<StepId, boolean>>>({});

  let smtp = $state<SmtpSettings>();
  let brand = $state<BrandSettings>();
  let list = $state<HTMLElement>();

  const states = $derived(Object.fromEntries(steps.map((id) => [id, stepState(id, answers)])));
  const count = $derived(steps.filter((id) => states[id].done).length);

  async function load<Key extends keyof Facts>(key: Key): Promise<void> {
    try {
      answers[key] = (await LOADERS[key]()) as Answers[Key];
    } catch (error) {
      console.error(`Failed to load ${key}:`, error);
      answers[key] = null;
    }
  }

  function show(id: StepId | ""): void {
    open = id;
    if (id) {
      opened[id] = true;
    }
  }

  /** Opens the step after this one. The button that was pressed goes away, the focus goes with the step. */
  async function next(id: StepId): Promise<void> {
    const after = steps[steps.indexOf(id) + 1] ?? "";
    show(after);
    await tick();
    list?.querySelector<HTMLButtonElement>(`[data-step="${after || id}"] h2 button`)?.focus();
  }

  /** What a step has saved shows in its row and in the state of the server */
  function saved(id: StepId): void {
    void load(SOURCE[id]);
    void load("status");
    void next(id);
  }

  async function start(): Promise<void> {
    await Promise.all([...new Set<keyof Facts>(["status", ...steps.map((id) => SOURCE[id])])].map(load));
    show(steps.find((id) => !states[id].done) ?? "");
  }

  $effect(() => {
    if (allowed) {
      untrack(() => void start());
    }
  });

  useShell(() => ({ bare: true }));
</script>

<svelte:head><title>{t("setup.next.title")} · Firmisto</title></svelte:head>

<LeaveGuard dirty={(smtp?.isDirty() ?? false) || (brand?.isDirty() ?? false)} />

{#snippet skip(id: StepId)}
  <span class="skip"><Button kind="link" onclick={() => next(id)}>{t("setup.next.skip")}</Button></span>
{/snippet}

<div class="ui start">
  {#if !currentUser.profile}
    <div class="note">
      {#if currentUser.loadFailed}
        <p role="alert">{t("errors.loadFailed")}</p>
        <Button kind="small" onclick={currentUser.loadUserData}>{t("prefs.retry")}</Button>
      {:else}
        <p role="status">{t("common.loading")}</p>
      {/if}
    </div>
  {:else if !allowed}
    <NoAccess title={t("setup.next.noAccess")} server>
      <Button href="/documents">{t("shell.error.toDocuments")}</Button>
    </NoAccess>
  {:else}
    <header>
      <b>Firmisto</b>
      <Button kind="link" href="/documents">{t("shell.error.toDocuments")}</Button>
    </header>
    <div class="head">
      <h1>{t("setup.next.title")}</h1>
      <p>{t("setup.next.done", { done: count, total: steps.length })}</p>
    </div>

    <div class="columns">
      <ol bind:this={list}>
        {#each steps as id (id)}
          <StepRow
            {id}
            state={states[id]}
            open={open === id}
            opened={!!opened[id]}
            ontoggle={() => show(open === id ? "" : id)}
          >
            {#if id === "mail"}
              <SmtpSettings bind:this={smtp} onsaved={() => saved(id)}>
                {#snippet actions()}{@render skip(id)}{/snippet}
              </SmtpSettings>
            {:else if id === "address"}
              <AddressStep
                url={states[id].text}
                insecure={!!answers.status && answers.status.address.status !== "ok"}
                onright={() => next(id)}
              >
                {#snippet actions()}{@render skip(id)}{/snippet}
              </AddressStep>
            {:else if id === "brand"}
              <BrandSettings bind:this={brand} onsaved={() => saved(id)}>
                {#snippet actions()}{@render skip(id)}{/snippet}
              </BrandSettings>
            {:else if id === "team"}
              {#if answers.mail !== undefined && !stepState("mail", answers).done}
                <p class="warning">{t("setup.team.noMail")}</p>
              {/if}
              <InviteForm
                roles={invitableRoles()}
                tone="plain"
                closeLabel={t("setup.next.skip")}
                onsent={() => load("team")}
                onclose={() => next(id)}
              />
            {:else}
              <DocumentStep />
            {/if}
          </StepRow>
        {/each}
      </ol>
      <ServerStatus status={answers.status} onretry={() => load("status")} />
    </div>
  {/if}
</div>

<style>
  .start {
    display: flex;
    flex-direction: column;
    min-height: 100%;
  }
  .note {
    display: grid;
    justify-items: start;
    gap: 12px;
    padding: 26px var(--gutter);
  }
  p {
    margin: 0;
  }

  header {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 0 14px;
    padding: max(8px, env(safe-area-inset-top)) var(--gutter) 0;
  }
  header b {
    font: 800 28px/44px var(--font-display);
  }
  .head {
    display: flex;
    flex-wrap: wrap;
    align-items: end;
    justify-content: space-between;
    gap: 8px 20px;
    padding: 8px var(--gutter) 18px;
  }
  h1 {
    font-size: clamp(52px, 7vw, 104px);
  }
  .head p {
    font-size: 14px;
    color: var(--text-2);
  }

  .columns {
    display: grid;
    flex: 1;
    grid-template-columns: minmax(0, 1fr) 360px;
    border-top: 1px solid var(--line);
  }
  ol {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .warning {
    padding-inline: var(--gutter);
    font-weight: 600;
  }
  .skip {
    margin-left: auto;
  }

  @media (max-width: 767.98px) {
    .columns {
      display: flex;
      flex-direction: column;
    }
    .columns > :global(aside) {
      order: -1;
    }
  }
</style>
