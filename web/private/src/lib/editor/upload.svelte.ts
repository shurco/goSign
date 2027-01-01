// Adding the pages of a PDF file to the template.
import { errorText } from "@/services/api-errors";
import { alertUploadWarnings, pdfRefusal } from "@/utils/file";
import { uploadPages } from "./api";
import type { Files } from "./files.svelte";
import type { Imports } from "./import-note.svelte";

export function createUpload(templateId: string, files: Files, imports: Imports) {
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
        imports.add(file, added);
        alertUploadWarnings(added.warnings);
      } catch (failure) {
        console.error("Failed to add pages:", failure);
        error = errorText(failure);
      }
      busy = false;
    }
  };
}
