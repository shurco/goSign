// The state of the signing page of one link. The position is in the history of the browser, so that
// the button "back" of a phone does the same as the one of the page. Every entry keeps the fragment of
// the address: a reloaded frame reads the origin of its parent from it, see events.ts.
import { pushState, replaceState } from "$app/navigation";
import { page } from "$app/state";
import type { Answers } from "@/editor/rules";
import { showLocale } from "@/i18n/index.svelte";
import { SvelteDate } from "svelte/reactivity";
import { draftValues, initialValues } from "./answers";
import type { Field } from "@/editor/form";
import { Draft } from "./draft.svelte";
import type { PortalEvent } from "./events";
import { pickLocale } from "./locale";
import { codeOf, fetchLogo, identify, loadDocument, markOpened, saveDraft, type Receipt } from "./requests";
import { REACTIONS } from "./endings";
import { Submission } from "./submission.svelte";
import { resolveStep, stepsFor, type Step } from "./steps";
import type { SignData } from "./types";
import { newSigning, type Signing } from "./signing";
import type { Strokes } from "./stroke";
import { Uploads } from "./uploads.svelte";

type Position = NonNullable<App.PageState["portal"]>;

export class PortalState {
  data = $state.raw<SignData | null>(null);
  /** The error when there is nothing to show */
  failure = $state.raw<unknown>(null);
  readonly submission = new Submission(this);
  values = $state<Answers>({});
  draft = $state.raw<Draft | null>(null);
  /** The logo of the organization as a data URL, "" until it is here and without one */
  logo = $state("");
  readonly uploads: Uploads;
  private signatures: Record<string, Signing> = {};
  private pagesAskedAt = 0;

  constructor(
    readonly token: string,
    readonly emit: (event: PortalEvent) => void
  ) {
    this.uploads = new Uploads(token, (fieldId, file) => {
      this.values[fieldId] = file;
      void this.draft?.save();
    });
  }

  /** Every answer that the rules see: the ones of the signers before and the own ones */
  answers = $derived.by((): Answers => ({ ...this.data?.answers, ...this.values }));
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
      const first = !this.data;
      this.take(await loadDocument(this.token));
      this.failure = null;
      if (first) {
        this.emit({ type: "ready" });
      }
    } catch (error) {
      showLocale(pickLocale(this.token));
      this.failure = error;
      this.emit({ type: "error", code: codeOf(error) });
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
    if (data.brand?.logo && !this.logo) {
      // Without its picture the page shows the name, which is next to it anyway
      fetchLogo(this.token).then(
        (picture) => (this.logo = picture),
        () => {}
      );
    }
    showLocale(pickLocale(this.token, data.locale ?? form?.locale));
    this.draft?.stop();
    this.draft = form ? this.newDraft(data) : null;
  }

  private newDraft({ form, me, answers, draft }: SignData): Draft {
    const role = me.role_id ?? "";
    return new Draft({
      // Answers typed in this tab that have not reached the server yet are not counted as saved
      stored: draftValues(form!, role, { ...answers, ...initialValues(form!, role, draft) }),
      collect: () => draftValues(this.data!.form!, this.data!.me.role_id ?? "", this.answers),
      send: (values, leaving) => saveDraft(this.token, values, leaving),
      // Only an answer that closes the document for this signer changes the screen
      refused: (error) => void (REACTIONS[codeOf(error)]?.kind === "closed" && this.load())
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

  signed(receipt: Receipt): void {
    this.draft?.stop();
    this.close(this.data!.state, "signed", { signed_at: receipt.signed_at });
    this.emit({ type: "signed" });
    if (receipt.completed) {
      this.emit({ type: "completed" });
    }
  }

  declined(): void {
    this.draft?.stop();
    this.close("declined", "declined", { declined_at: new SvelteDate().toISOString() });
    this.emit({ type: "declined" });
  }

  /** What the server has just done, without asking it again */
  private close(state: SignData["state"], mine: "signed" | "declined", times: Partial<SignData["me"]>): void {
    const data = this.data!;
    const signers = data.signers?.map((signer) => (signer.me ? { ...signer, state: mine } : signer));
    this.data = { ...data, state, signers, me: { ...data.me, ...times, state: mine } };
    replaceState(location.hash, { portal: { step: "end" } });
  }

  /** The drawing of the signature that stands in the line of the signers */
  drawnSignature(): Strokes | undefined {
    const field = this.data?.form?.fields.find((found) => found.type === "signature" && this.signatures[found.id]);
    const signing = field && this.signatures[field.id];
    return signing?.method === "drawn" && signing.strokes.lines.length ? signing.strokes : undefined;
  }

  /** Clears the own answers and signatures */
  restart(): void {
    const { form, me } = this.data!;
    this.values = initialValues(form!, me.role_id ?? "");
    this.signatures = {};
    this.uploads.states = {};
    void this.draft?.save();
    // Not by go(): the signer starts over and does not return to the review from here
    pushState(location.hash, { portal: { step: this.questions[0]?.key ?? "review" } });
  }

  /** A new entry of the history, which remembers how far behind the review lies. */
  go(position: Omit<Position, "review">): void {
    const at = page.state.portal;
    const fromReview = this.step?.kind === "review" && !at?.over;
    const review = at?.review ? at.review + 1 : fromReview ? 1 : undefined;
    pushState(location.hash, { portal: { ...position, review } });
  }

  /** From a place in the document: to its question, wherever the signer stands. */
  openQuestion(id: string): void {
    const there = this.step?.key === id && !page.state.portal?.over;
    if (there || this.steps[0].kind === "identify") {
      return;
    }
    void this.draft?.save();
    if (this.step?.kind === "intro") {
      this.open(); // the same as "Start"
    }
    this.go({ step: id });
  }

  /** From a question: to the next step, or back to the review that opened it. */
  next(): void {
    void this.draft?.save();
    const review = page.state.portal?.review;
    if (review) {
      history.go(-review);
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
    try {
      await identify(this.token, name, email);
    } catch (error) {
      const kind = REACTIONS[codeOf(error)]?.kind;
      if (kind === "closed" || kind === "reload") {
        return this.load();
      }
      throw error;
    }
    this.take(await loadDocument(this.token));
    replaceState(location.hash, { portal: { step: "intro" } });
  }
}
