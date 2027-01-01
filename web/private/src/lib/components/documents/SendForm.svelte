<!-- "Who are we sending to?": the signers, their order, the document and the deadline. -->
<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { goto, replaceState } from "$app/navigation";
  import { useCurrentUser } from "@/composables/useCurrentUser.svelte";
  import { roleTone } from "@/editor/roles";
  import { t } from "@/i18n/index.svelte";
  import Band from "@/ui/Band.svelte";
  import Button from "@/ui/Button.svelte";
  import Choice from "@/ui/Choice.svelte";
  import Field from "@/ui/Field.svelte";
  import InkLine from "@/ui/InkLine.svelte";
  import { toast } from "@/ui/toast.svelte";
  import DocumentPicker from "./DocumentPicker.svelte";
  import LinksDialog from "./LinksDialog.svelte";
  import type { Way } from "./send";
  import type { Source } from "./send-source";
  import SendActions from "./SendActions.svelte";
  import { createSending, type SentDocument } from "./sending.svelte";
  import SignerCard from "./SignerCard.svelte";

  // The form is made anew for another source, so the first value is the one that counts
  let { source }: { source: Source } = $props();

  const currentUser = useCurrentUser();
  const zone = () => currentUser.organization?.timezone || "UTC";
  const mail = $derived(currentUser.profile?.mail_ready !== false);
  let gone = false;
  // svelte-ignore state_referenced_locally
  const sending = createSending(source, {
    zone,
    // A reload of the page goes on with this draft
    onstored: (id) => gone || replaceState(`/documents/new?draft=${id}`, {})
  });
  const values = sending.values;

  /** The document that was sent and whose links have to be passed on */
  let linked = $state.raw<SentDocument | null>(null);
  let linksOpen = $state(false);

  const ordered = $derived(values.mode === "sequential" && values.people.length > 1);
  // With its template gone a draft still has signers: their roles are then in the order of the list
  const roles = $derived(sending.form?.roles ?? values.people.map((person) => ({ id: person.role_id, name: "" })));
  const roleName = (id: string) => roles.find((role) => role.id === id)?.name ?? "";
  const steps = $derived(
    values.people.map((person, i) => {
      const name = person.name.trim() || roleName(person.role_id) || t("send.signer", { n: i + 1 });
      return {
        label: ordered ? `${i + 1}. ${name}` : name,
        state: person.name.trim() ? ("open" as const) : ("waiting" as const)
      };
    })
  );
  const errorAt = (field: string) => sending.problems.find((problem) => problem.field === field)?.text;

  $effect(() => {
    sending.change();
  });
  // Leaving the page does not lose the last second of changes
  onDestroy(() => {
    gone = true;
    if (sending.autosave.dirty && sending.chosen) {
      sending.autosave.close();
    }
  });

  function move(from: number, by: -1 | 1): void {
    const people = [...values.people];
    [people[from], people[from + by]] = [people[from + by], people[from]];
    values.people = people;
  }

  function fillMe(i: number): void {
    const user = currentUser.userData;
    if (user) {
      values.people[i].name = `${user.first_name} ${user.last_name}`.trim();
      values.people[i].email = user.email;
    }
  }

  /** The editor of a template; its "Send" leads back here with everything typed so far. */
  async function edit(templateId: string, fieldId = ""): Promise<void> {
    await sending.leaveFor(templateId);
    await goto(`/templates/${templateId}/edit${fieldId ? `?field=${encodeURIComponent(fieldId)}` : ""}`);
  }

  // An email cannot be taken back, so there is no "Undo" here
  function leave(id: string): void {
    toast(t("send.sent"), { link: { label: t("send.open"), href: `/documents/${id}` } });
    void goto("/documents?group=others");
  }

  async function send(way: Way): Promise<void> {
    const sent = await sending.send(way);
    if (!sent) {
      // The server may have lost its mail settings since the page was opened
      if (sending.refusal) {
        void currentUser.loadUserData();
      }
    } else if (sent.signers.some((signer) => signer.delivery === "link")) {
      linked = sent;
      linksOpen = true;
    } else {
      leave(sent.id);
    }
  }

  // The document is sent: closing the links leads on
  $effect(() => {
    if (linked && !linksOpen) {
      const { id } = linked;
      untrack(() => leave(id));
    }
  });
</script>

<svelte:window onbeforeunload={(event) => sending.autosave.dirty && sending.chosen && event.preventDefault()} />
<svelte:document onvisibilitychange={() => document.visibilityState === "visible" && sending.refresh()} />

<Band tone="lilac">
  <div class="head">
    <!-- Without a document there are no signers to ask about yet -->
    <h1>{steps.length ? t("send.title") : t("send.chooseTitle")}</h1>
    {#if steps.length}
      <div class="line">
        <InkLine {steps} size="band" label="" />
      </div>
    {/if}
  </div>
</Band>

<!-- After sending nothing here can be changed -->
<div class="columns" inert={!!linked || !!sending.busy}>
  <div class="document">
    <DocumentPicker
      name={sending.name}
      error={errorAt("document")}
      onpick={(id) => sending.choose(id)}
      onupload={(id) => edit(id)}
    />
  </div>

  <div class="people">
    {#if values.people.length > 1}
      <div class="order">
        <Choice
          label={t("send.order")}
          options={[
            { value: "sequential", label: t("send.sequential") },
            { value: "parallel", label: t("send.parallel") }
          ]}
          bind:value={values.mode}
        />
        {#if mail}
          <!-- Both say when the emails go out -->
          <p>{t(values.mode === "sequential" ? "send.sequentialHint" : "send.parallelHint")}</p>
        {/if}
      </div>
    {/if}
    {#each values.people as person, i (person.role_id)}
      <SignerCard
        bind:person={values.people[i]}
        number={i + 1}
        role={roleName(person.role_id)}
        tone={roleTone({ roles }, person.role_id)}
        {ordered}
        last={i === values.people.length - 1}
        error={errorAt(`signer-${i}-email`)}
        onmove={(by) => move(i, by)}
        onme={() => fillMe(i)}
      />
    {/each}
    {#if sending.chosen && !sending.own}
      <!-- The template says how many people sign -->
      <Button kind="small" onclick={() => edit(sending.templateId)}>{t("send.moreSigners")}</Button>
    {/if}
  </div>

  <div class="options">
    <div data-field="date">
      <Field
        label={t("send.deadline")}
        type="date"
        min={sending.today}
        hint="{t('send.zone', { zone: zone() })}. {t('reminders.noDeadlineHint')}"
        error={errorAt("date")}
        bind:value={values.date}
      />
    </div>
    {#if mail}
      <div data-field="reminders">
        <Field
          label={t("reminders.field")}
          hint={t("reminders.fieldHint")}
          error={errorAt("reminders")}
          bind:value={values.reminders}
        />
      </div>
    {/if}
    <Field label={t("send.message")} type="textarea" maxlength={1000} bind:value={values.message} />
    <SendActions
      {sending}
      {mail}
      serverAdmin={!!currentUser.profile?.server_admin}
      onsend={send}
      onfix={(fieldId) => edit(sending.templateId, fieldId)}
    />
  </div>
</div>

{#if linked}
  <LinksDialog
    bind:open={linksOpen}
    documentId={linked.id}
    signers={linked.signers.filter((signer) => signer.delivery === "link")}
    roles={sending.form?.roles}
  />
{/if}

<style>
  .head {
    padding-block: 8px 16px;
  }
  h1 {
    margin: 0;
    font-size: clamp(52px, 9vw, 80px);
  }
  .line {
    margin-inline: calc(-1 * var(--gutter));
    margin-top: 14px;
  }
  .columns {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 330px);
    grid-template-areas:
      "people document"
      "people options";
    grid-template-rows: auto 1fr;
    align-items: start;
    column-gap: 34px;
    padding: 22px var(--gutter);
  }
  .document {
    grid-area: document;
  }
  .people {
    grid-area: people;
    margin-bottom: 16px;
  }
  .options {
    grid-area: options;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .order {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 12px;
    margin-bottom: 14px;
  }
  .order p {
    flex: 1 1 200px;
    margin: 0;
    font-size: 14px;
  }

  /* One column. The options are no box of their own, so the bar of buttons sticks over the whole page */
  @media (max-width: 959.98px) {
    .columns {
      display: block;
      padding-bottom: 0;
    }
    .options {
      display: contents;
    }
  }
</style>
