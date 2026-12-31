// The state of the signing page of one link. The position is in the history of the browser, so that
// the button "back" of a phone does the same as the one of the page.
import { pushState, replaceState } from "$app/navigation";
import { page } from "$app/state";
import type { Answers } from "@/editor/rules";
import { showLocale } from "@/i18n/index.svelte";
import { ApiError } from "@/services/api";
import { allAnswers, draftValues, initialValues } from "./answers";
import type { Field } from "@/editor/form";
import { Draft } from "./draft.svelte";
import type { PortalEvents } from "./events";
import { pickLocale } from "./locale";
import { identify, loadDocument, markOpened, saveDraft } from "./requests";
import { resolveStep, stepsFor, type Step } from "./steps";
import type { SignData } from "./types";
import { newSigning, type Signing } from "./signing";
import { Uploads } from "./uploads.svelte";

type Position = NonNullable<App.PageState["portal"]>;

const CLOSING = new Set(["not_found", "not_your_turn", "already_signed", "completed", "declined", "expired", "voided"]);

/** The code of an error of the server, "network" if there was no answer. */
export function codeOf(error: unknown): string {
  if (error instanceof ApiError) {
    return error.code ?? "internal";
  }
  return error instanceof TypeError ? "network" : "internal";
}

export class PortalState {
  data = $state.raw<SignData | null>(null);
  /** The code of the error when there is nothing to show */
  failure = $state<string | null>(null);
  values = $state<Answers>({});
  draft = $state.raw<Draft | null>(null);
  readonly uploads: Uploads;
  private signatures: Record<string, Signing> = {};
  private pagesAskedAt = 0;

  constructor(
    readonly token: string,
    readonly events: PortalEvents
  ) {
    this.uploads = new Uploads(token, (fieldId, file) => {
      this.values[fieldId] = file;
      void this.draft?.save();
    });
  }

  answers = $derived.by(() => allAnswers(this.data?.answers ?? {}, this.values));
  steps = $derived.by((): Step[] => {
    const { form, me } = this.data ?? {};
    return form && me ? stepsFor(form, this.answers, me) : [];
  });
  step = $derived.by((): Step | null =>
    this.data?.form ? resolveStep(this.steps, this.data.form, page.state.portal?.step) : null
  );
  questions = $derived(this.steps.filter((step) => step.kind === "question"));

  async load(): Promise<void> {
    try {
      this.take(await loadDocument(this.token));
      this.failure = null;
      this.events.ready();
    } catch (error) {
      showLocale(pickLocale(this.token));
      this.failure = codeOf(error);
      this.events.error(this.failure);
    }
  }

  /** The addresses of the page pictures live an hour or two: asks for new ones, not in a loop. */
  async refreshPages(): Promise<void> {
    if (Date.now() - this.pagesAskedAt < 60_000) {
      return;
    }
    this.pagesAskedAt = Date.now();
    const fresh = await loadDocument(this.token).catch(() => null);
    if (fresh?.pages && this.data) {
      this.data = { ...this.data, pages: fresh.pages };
    }
  }

  open(): void {
    markOpened(this.token).catch(() => {});
  }

  /** Puts the answer of the server in place. Answers typed in this tab stay. */
  private take(data: SignData): void {
    const { form, me } = data;
    if (form) {
      this.values = { ...initialValues(form, me.role_id ?? "", data.draft), ...this.values };
    }
    this.data = data;
    showLocale(pickLocale(this.token, data.locale ?? form?.locale));
    this.draft?.stop();
    this.draft = form ? this.newDraft() : null;
  }

  private newDraft(): Draft {
    return new Draft({
      collect: () => draftValues(this.data!.form!, this.data!.me.role_id ?? "", this.answers),
      send: (values, leaving) => saveDraft(this.token, values, leaving),
      // Only an answer that closes the document for this signer changes the screen
      refused: (error) => void (CLOSING.has(codeOf(error)) && this.load())
    });
  }

  /** Made at the first look at the field, then kept while the tab lives */
  signingOf(field: Field): Signing {
    if (!this.signatures[field.id]) {
      const made = $state(newSigning(field, this.data?.me.name ?? ""));
      this.signatures[field.id] = made;
    }
    return this.signatures[field.id];
  }

  go(position: Position): void {
    pushState("", { portal: position });
  }

  /** From a question: to the next step, or back to the review that opened it. */
  next(): void {
    void this.draft?.save();
    if (page.state.portal?.review) {
      history.back();
      return;
    }
    const at = this.steps.findIndex((step) => step.key === this.step?.key);
    this.go({ step: this.steps[at + 1]?.key ?? "review" });
  }

  back(): void {
    void this.draft?.save();
    history.back();
  }

  /** The button of a person, not the load: mail scanners open links too. */
  start(): void {
    this.open();
    this.go({ step: this.steps[this.steps.findIndex((step) => step.kind === "intro") + 1].key });
  }

  async identify(name: string, email: string): Promise<void> {
    await identify(this.token, name, email);
    this.take(await loadDocument(this.token));
    replaceState("", { portal: { step: "intro" } });
  }
}
