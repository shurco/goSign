// Files of the signer on their way to the server. They go on while the signer walks on.
import { t } from "@/i18n/index.svelte";
import { errorText } from "@/services/api-errors";
import { codeOf, uploadFile, type UploadedFile } from "./requests";

const MAX_FILE = 10 * (1 << 20);

export interface Upload {
  /** 0 to 1 while the file is on its way */
  progress?: number;
  error?: string;
}

export class Uploads {
  states = $state<Record<string, Upload>>({});

  constructor(
    private token: string,
    private done: (fieldId: string, file: UploadedFile) => void
  ) {}

  busy = $derived(Object.values(this.states).some((upload) => upload.progress !== undefined));
  errors = $derived(Object.entries(this.states).filter(([, upload]) => upload.error));

  async send(fieldId: string, file: File): Promise<void> {
    if (this.states[fieldId]?.progress !== undefined) {
      return;
    }
    if (file.size > MAX_FILE) {
      this.states[fieldId] = { error: t("portal.file.tooLarge") };
      return;
    }
    this.states[fieldId] = { progress: 0 };
    try {
      const sent = await uploadFile(this.token, fieldId, file, (progress) => (this.states[fieldId] = { progress }));
      this.done(fieldId, sent);
      this.states[fieldId] = {};
    } catch (error) {
      // The content is the only thing the server refuses a file for
      const refused = codeOf(error) === "fields_invalid";
      this.states[fieldId] = { error: refused ? t("portal.file.type") : errorText(error) };
    }
  }
}
