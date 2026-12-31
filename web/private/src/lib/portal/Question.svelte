<!-- One question on a screen. -->
<script lang="ts">
  import { untrack, type Snippet } from "svelte";
  import type { Field } from "@/editor/form";
  import { fieldStates } from "@/editor/rules";
  import { t } from "@/i18n/index.svelte";
  import Button from "@/ui/Button.svelte";
  import InkLine from "@/ui/InkLine.svelte";
  import type { InkStep } from "@/ui/ink";
  import Answer from "./Answer.svelte";
  import { questionTitle } from "./display";
  import DocumentView from "./DocumentView.svelte";
  import QuestionDots from "./QuestionDots.svelte";
  import type { PortalState } from "./state.svelte";
  import Screen from "./Screen.svelte";
  import Who from "./Who.svelte";
  import { validate, type Problem } from "./validate";
  import { isSignature } from "./answers";

  let { portal, field, sender, menu }: { portal: PortalState; field: Field; sender: string; menu: Snippet } = $props();

  const title = $derived(questionTitle(field, portal.data!.form!));
  const required = $derived(fieldStates(portal.data!.form!.fields, portal.answers).get(field.id)!.required);
  // Shown after "Next", not while typing
  let problem = $state.raw<Problem | null>(untrack(() => portal.submission.problems[field.id] ?? null));
  const at = $derived(portal.questions.findIndex((step) => step.key === field.id));
  const line = $derived(
    portal.questions.map((step, i): InkStep => ({
      label: step.key,
      state: i < at ? "done" : i === at ? "open" : "waiting"
    }))
  );
  const counter = $derived(t("portal.counter", { n: at + 1, total: portal.questions.length }));

  function change(value: unknown): void {
    portal.values[field.id] = value;
    problem = null;
    delete portal.submission.problems[field.id];
  }

  /** The pad writes the typed name by itself, so leaving a signature out has to take it back */
  function skip(): void {
    if (field.type === "signature" || field.type === "initials") {
      change("");
    }
    portal.next();
  }

  /** A drawing that is not yet a signature */
  function tooSmall(): boolean {
    if (!isSignature(field.type) || field.type === "stamp" || portal.values[field.id]) {
      return false;
    }
    const signing = portal.signingOf(field);
    return signing.method === "drawn" && signing.strokes.lines.length > 0;
  }

  function submit(event: Event): void {
    event.preventDefault();
    if (tooSmall()) {
      portal.signingOf(field).tries++;
      return; // the pad says what is wrong
    }
    problem = validate(field, portal.values[field.id], required);
    if (!problem) {
      portal.next();
    }
  }

  /** Each screen starts in its field: a key held down must not run through the questions */
  function held(event: KeyboardEvent): void {
    if (event.key === "Enter" && event.repeat) {
      event.preventDefault();
    }
  }

  /** Enter goes on also when the focus is on no control, as after a new screen */
  function enter(event: KeyboardEvent): void {
    const target = event.target as Element;
    if (event.key === "Enter" && !event.repeat && (target === document.body || target.tagName === "H1")) {
      document.querySelector<HTMLFormElement>("#question")?.requestSubmit();
    }
  }

  function readDocument(): void {
    portal.open();
    portal.go({ step: field.id, over: "document" });
  }
</script>

<svelte:window onkeydown={enter} />

<Screen tone="red" {sender} {counter} {menu}>
  <InkLine steps={line} size="row" names={false} label="" />
  {#if portal.data!.pages?.length}
    <button type="button" class="strip" aria-label={t("portal.document.read")} onclick={readDocument}>
      <DocumentView {portal} current={field.id} strip />
    </button>
  {/if}
  <h1>{title}</h1>
  <Who me={portal.data!.me} />
  <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
  <form id="question" onsubmit={submit} onkeydown={held} novalidate>
    <Answer {portal} {field} label={title} onvalue={change} />
  </form>
  <p role="alert">{problem ? ("message" in problem ? problem.message : t(problem.key, problem.params)) : ""}</p>
  {#if field.hint.title || field.hint.text}
    <p><strong>{field.hint.title}</strong> {field.hint.text}</p>
  {/if}
  <QuestionDots {portal} current={field.id} />
  {#snippet footer()}
    <Button kind="link" onclick={() => portal.back()}>{t("common.back")}</Button>
    {#if !required}
      <Button kind="link" onclick={skip}>{t("portal.skip")}</Button>
    {/if}
    <Button type="submit" form="question">{t("portal.next")}</Button>
  {/snippet}
</Screen>

<style>
  .strip {
    display: block;
    width: 100%;
    padding: 0;
    border: 0;
    text-align: left;
    background: var(--paper);
    cursor: pointer;
  }
  /* A low window has a lower strip, so that the answer is in sight */
  @media (max-height: 700px) {
    .strip {
      --strip: 88px;
    }
  }
  /* The pane beside the question shows the document */
  @media (min-width: 900px) {
    .strip {
      display: none;
    }
  }
</style>
