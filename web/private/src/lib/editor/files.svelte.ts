// The pictures of the pages. They are not part of the form: undo never takes them away.
import { fileUrl } from "@/services/api-base";
import type { PageDocument, PagePicture } from "./api";

/** An address holds for an hour or two, so an expired one is asked for again, but not in a loop. */
const RELOAD_PAUSE_MS = 30_000;

export function createFiles(initial: PageDocument[], reload: () => Promise<PageDocument[]>) {
  let documents = $state.raw(initial);
  const byId = $derived(Object.fromEntries(documents.map((document) => [document.id, document.preview_images[0]])));
  let reloaded = 0;
  let pending: Promise<void> | null = null;

  async function load(): Promise<void> {
    try {
      documents = await reload();
    } catch (error) {
      console.error("Failed to load the addresses of the pages:", error);
    }
    pending = null;
  }

  return {
    picture(fileId: string): PagePicture | undefined {
      const picture = byId[fileId];
      return picture && { ...picture, url: fileUrl(picture.url), thumb_url: fileUrl(picture.thumb_url) };
    },
    /** Height of a page over its width. A page without a picture is A4. */
    ratio(fileId: string): number {
      const size = byId[fileId]?.metadata;
      return size?.width && size.height ? size.height / size.width : Math.SQRT2;
    },
    replace(all: PageDocument[]): void {
      documents = all;
    },
    add(added: PageDocument[]): void {
      documents = [...documents, ...added];
    },
    /** Asks for new addresses after a picture has not loaded. */
    refresh(): void {
      if (!pending && Date.now() - reloaded > RELOAD_PAUSE_MS) {
        reloaded = Date.now();
        pending = load();
      }
    }
  };
}

export type Files = ReturnType<typeof createFiles>;
