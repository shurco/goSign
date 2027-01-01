// The send page in this tab: the draft that saves itself and the sending of it.
import { untrack } from "svelte";
import { loadTemplate } from "@/editor/api";
import { createAutosave } from "@/editor/autosave.svelte";
import { newId } from "@/editor/commands/factory";
import { namedRoles } from "@/editor/commands/people";
import type { Form } from "@/editor/form";
import { displayName } from "@/editor/naming";
import { ApiError, apiGet, apiPatch, apiPost } from "@/services/api";
import { errorText } from "@/services/api-errors";
import { parseDays } from "./reminders";
import { checkSend, dayIn, draftBody, endOfDay, peopleOf, sendWarnings, type Way } from "./send";
import { forget, keep, type Source } from "./send-source";

export interface SentDocument {
  id: string;
  signers: { id: string; role_id: string; name: string; email: string; delivery: "email" | "link" }[];
}

/** What the server says is wrong with the form, `id` is empty if it is not about one field. */
export interface Refused {
  id: string;
  name: string;
  text: string;
}

export interface SendingOptions {
  /** The time zone of the organization */
  zone: () => string;
  /** The draft is stored for the first time */
  onstored: (id: string) => void;
}

export function createSending(source: Source, { zone, onstored }: SendingOptions) {
  // Chosen before the first request: a request that is repeated makes no second document
  const id = source.id || newId();
  let stored = !!source.id;
  let posted = false;
  /** Sent: nothing on the screen is written any more */
  let done = false;

  let templateId = $state(source.templateId);
  let templateName = $state(source.templateName);
  let title = $state(source.title);
  let own = $state.raw(source.own);
  let form = $state.raw(source.form);
  const values = $state({
    mode: source.mode,
    date: source.date,
    reminders: source.reminders,
    message: source.message,
    people: source.people
  });
  let way = $state<Way>("send");
  let attempted = $state<Way | null>(null);
  let busy = $state<Way | null>(null);
  let refusal = $state("");
  let refused = $state.raw<Refused[]>([]);

  // Apart, so that a profile which is read again does not count as a change
  const timezone = $derived(zone());
  const today = () => dayIn(Date.now(), timezone);
  const chosen = $derived(!!form && (!!own || !!templateId));

  const data = $derived({
    templateId,
    own,
    title,
    message: values.message,
    // Null is the choice of no deadline. A day that has passed is not stored: the draft keeps what it has.
    expires_at: !values.date ? null : values.date >= today() ? endOfDay(values.date, timezone) : undefined,
    // Days that are not finished yet are not sent, and the draft keeps those it has
    reminder_days: parseDays(values.reminders) ?? undefined,
    signers: draftBody(values.people, values.mode, way)
  });

  /** A draft is written as it is now. A document of this id may be there after a lost answer. */
  async function write(body: typeof data, revision: number): Promise<number> {
    const { templateId: template, own: ownForm, ...rest } = body;
    const rests = { ...rest, ...(source.locale && { locale: source.locale }) };
    if (!stored) {
      const again = posted;
      posted = true;
      await apiPost("/documents", { id, ...rests, ...(ownForm ? { form: ownForm } : { template_id: template }) });
      stored = true;
      onstored(id);
      if (!again) {
        return revision;
      }
      // The first request may have stored it, and then this one has changed nothing
    }
    // A draft keeps its own form if the body names neither
    await apiPatch(`/documents/${id}`, { ...rests, ...(ownForm ? {} : { template_id: template }) });
    return revision;
  }

  const autosave = createAutosave<typeof data>({
    form: () => data,
    revision: 0,
    write,
    keep: () => {},
    drop: () => {}
  });
  // Opening the page is not a change. What was kept on the way through the editor is stored nowhere yet.
  if (source.unsaved) {
    autosave.reset({} as typeof data, 0);
  }

  function apply(next: { name: string; content: Form }): void {
    form = { ...next.content, roles: namedRoles(next.content.roles) };
    templateName = next.name;
    const people = peopleOf(form.roles, values.people);
    if (JSON.stringify(people) !== JSON.stringify(values.people)) {
      values.people = people;
    }
  }

  /** Sent: there is nothing to save any more */
  function finished(sent: SentDocument): SentDocument {
    done = true;
    forget();
    autosave.reset(data, 0);
    return sent;
  }

  return {
    values,
    autosave,
    get templateId() {
      return templateId;
    },
    /** The document has a form of its own: there is no template to open */
    get own() {
      return !!own;
    },
    get form() {
      return form;
    },
    /** What is chosen, in words */
    get name() {
      return templateName;
    },
    get chosen() {
      return chosen;
    },
    get today() {
      return today();
    },
    /** The button that is working */
    get busy() {
      return busy;
    },
    /** What stops the last way of sending that was pressed */
    get problems() {
      return attempted ? checkSend({ ...values, chosen, today: today() }, attempted) : [];
    },
    get warnings() {
      return form ? sendWarnings(values.people, form) : [];
    },
    get refusal() {
      return refusal;
    },
    get refused() {
      return refused;
    },
    /** Call in an effect: it runs again after every change of what is on the screen. */
    change(): void {
      void data;
      if (chosen && !done) {
        // The autosave reads and writes its own state, which must not run the effect again
        untrack(() => autosave.change());
      }
    },
    async choose(next: string): Promise<void> {
      refusal = "";
      refused = [];
      try {
        const template = await loadTemplate(next);
        templateId = next;
        own = null;
        title = template.name;
        apply(template);
      } catch (error) {
        console.error("Failed to load the template:", error);
        refusal = errorText(error);
      }
    },
    /** The template may have been changed in another tab: the roles follow, the names stay. */
    async refresh(): Promise<void> {
      if (own || !templateId || busy || done) {
        return;
      }
      try {
        const template = await loadTemplate(templateId);
        if (title === templateName) {
          title = template.name;
        }
        apply(template);
      } catch (error) {
        console.error("Failed to read the template again:", error);
      }
    },
    /** Writes the draft and keeps the people for the way back from the editor. */
    async leaveFor(template: string): Promise<void> {
      if (chosen) {
        await autosave.flush();
      }
      keep({ templateId: template, id: stored ? id : "", ...$state.snapshot(values) });
    },
    /** Null if it has not been sent: the reason is on the screen. */
    async send(how: Way): Promise<SentDocument | null> {
      if (busy) {
        return null;
      }
      attempted = how;
      refusal = "";
      refused = [];
      if (checkSend({ ...values, chosen, today: today() }, how).length) {
        return null;
      }
      busy = how;
      way = how;
      try {
        autosave.change();
        await autosave.flush();
        // Always written before it is sent: a draft that was just opened still has on the server what an
        // earlier visit stored. The direct write also tells why it cannot be written.
        await write(data, 0);
        return finished((await apiPost<SentDocument>(`/documents/${id}/send`)).data);
      } catch (error) {
        console.error("Failed to send the document:", error);
        // Sent by an earlier press whose answer was lost
        if (error instanceof ApiError && error.code === "already_sent") {
          return finished((await apiGet<SentDocument>(`/documents/${id}`)).data);
        }
        refusal = errorText(error);
        const fields: Record<string, string> = (error instanceof ApiError && error.data?.fields) || {};
        refused = Object.entries(fields).map(([id, text]) => {
          const field = form?.fields.find((candidate) => candidate.id === id);
          const name = field ? displayName(field, form!) : "";
          // The server calls a field without a name by its id
          return { id, name, text: name ? text.replace(`"${id}"`, `"${name}"`) : text };
        });
        return null;
      } finally {
        busy = null;
      }
    }
  };
}

export type Sending = ReturnType<typeof createSending>;
