// The two things that close the way of the signer: signing and declining.
import { isAnswer } from "@/editor/checks";
import { isSignature, sendValues } from "./answers";
import type { Field } from "@/editor/form";
import { fieldStates, type Answers } from "@/editor/rules";
import { getLocale, t } from "@/i18n/index.svelte";
import { errorText } from "@/services/api-errors";
import { ApiError } from "@/services/api";
import { REACTIONS } from "./endings";
import { codeOf, complete, decline, type Receipt } from "./requests";
import type { PortalState } from "./state.svelte";
import { validate, type Problem } from "./validate";

const MAX_ANSWERS = 5 << 20;
/** The text of internal/docform/image.go. The server puts it on whichever picture comes last. */
const TOO_MANY_PIXELS = "The images have too many pixels together";

export class Submission {
  busy = $state(false);
  /** Said above the button */
  message = $state("");
  consentChanged = $state(false);
  /** Errors of fields that the check before sending or the server has found */
  problems = $state<Record<string, Problem>>({});
  receipt = $state.raw<Receipt | null>(null);
  declineReason = $state<string | null>(null);
  /** Kept while the tab lives, so the signer sees, sends and repeats the same number */
  private ids: Record<string, string> = {};

  constructor(private portal: PortalState) {}

  /** The number printed below a signature, made by the page at the first look. */
  signatureId(field: Field): string {
    if (!this.ids[field.id]) {
      const bytes = crypto.getRandomValues(new Uint8Array(4));
      const hex = [...bytes].map((byte) => byte.toString(16).padStart(2, "0")).join("");
      this.ids[field.id] = `${field.type === "stamp" ? "STMP" : "SIG"}-${hex.toUpperCase()}`;
    }
    return this.ids[field.id];
  }

  private values(): Answers {
    const { form, me } = this.portal.data!;
    const values = sendValues(form!, me.role_id ?? "", this.portal.answers);
    for (const field of form!.fields) {
      if (isSignature(field.type) && isAnswer(values[field.id])) {
        values[`${field.id}_signature_id`] = this.signatureId(field);
        values[`${field.id}_method`] = field.type === "stamp" ? "upload" : this.portal.signingOf(field).method;
      }
    }
    return values;
  }

  private check(): Record<string, Problem> {
    const states = fieldStates(this.portal.data!.form!.fields, this.portal.answers);
    const found = this.portal.questions.flatMap(({ field }) => {
      const problem = validate(field, this.portal.values[field.id], states.get(field.id)!.required);
      return problem ? [[field.id, problem] as const] : [];
    });
    return Object.fromEntries(found);
  }

  private showFirstProblem(): void {
    const first = this.portal.questions.find(({ field }) => this.problems[field.id]);
    if (first) {
      this.portal.go({ step: first.key });
    } else {
      this.message = t("portal.errors.rejected");
    }
  }

  private blocked(values: Answers): boolean {
    this.problems = this.check();
    if (Object.keys(this.problems).length) {
      this.showFirstProblem();
      return true;
    }
    if (this.portal.uploads.busy) {
      this.message = t("portal.review.uploading");
    } else if (new Blob([JSON.stringify(values)]).size > MAX_ANSWERS) {
      this.message = t("portal.errors.tooLarge");
    }
    return this.message !== "";
  }

  async sign(): Promise<void> {
    this.message = "";
    const { consent } = this.portal.data!;
    const values = this.values();
    if (this.busy || !consent || this.blocked(values)) {
      return;
    }
    this.busy = true;
    const locale = getLocale() in consent.texts ? getLocale() : (consent.locale ?? "en");
    try {
      this.receipt = await complete(this.portal.token, values, { version: consent.version, locale });
      this.portal.signed(this.receipt);
    } catch (error) {
      await this.react(error);
    } finally {
      this.busy = false;
    }
  }

  async decline(reason: string): Promise<void> {
    if (this.busy) {
      return;
    }
    this.busy = true;
    this.message = "";
    try {
      await decline(this.portal.token, reason.trim());
      this.declineReason = reason.trim();
      this.portal.declined();
    } catch (error) {
      await this.react(error);
    } finally {
      this.busy = false;
    }
  }

  private async react(error: unknown): Promise<void> {
    const reaction = REACTIONS[codeOf(error)];
    if (reaction?.kind === "field") {
      this.rejected((error as ApiError).data?.fields ?? {});
    } else if (reaction?.kind === "consent") {
      this.consentChanged = true;
      await this.portal.load();
    } else if (reaction?.kind === "closed" || reaction?.kind === "reload") {
      await this.portal.load();
    } else {
      this.message = errorText(error);
    }
  }

  /** The words of the server are in English: the signer gets ours. */
  private rejected(fields: Record<string, string>): void {
    // All pictures together are not the fault of one field: said above the button
    if (fields["*"] || Object.values(fields).includes(TOO_MANY_PIXELS)) {
      this.message = t("portal.errors.tooLarge");
      return;
    }
    const own = this.check();
    this.problems = Object.fromEntries(
      Object.keys(fields).map((id) => [id, own[id] ?? { key: "portal.errors.rejected" }])
    );
    this.showFirstProblem();
  }
}
