// Adding the pages of a PDF file to the template.
import { errorText } from "@/services/api-errors";
import { alertUploadWarnings, pdfRefusal } from "@/utils/file";
import { uploadPages } from "./api";
import { addPages } from "./commands/pages";
import type { Files } from "./files.svelte";
import type { Editor } from "./state.svelte";

export function createUpload(templateId: string, editor: Editor, files: Files) {
  let busy = $state(false);
  let error = $state("");

  return {
    get busy() {
      return busy;
    },
    /** Why the last file has not been added */
    get error() {
      return error;
    },
    dismiss: () => (error = ""),
    async take(file: File): Promise<void> {
      if (busy) {
        return;
      }
      error = pdfRefusal(file) ?? "";
      if (error) {
        return;
      }
      busy = true;
      try {
        const added = await uploadPages(templateId, file);
        files.add(added.documents);
        editor.run(addPages(added.pages, added.fields, added.field_signers));
        alertUploadWarnings(added.warnings);
      } catch (failure) {
        console.error("Failed to add pages:", failure);
        error = errorText(failure);
      }
      busy = false;
    }
  };
}
