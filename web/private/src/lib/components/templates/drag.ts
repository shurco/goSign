// A row of a template dragged to a folder. Its own type keeps it apart from a dragged file.

import type { Attachment } from "svelte/attachments";

const TYPE = "application/x-firmisto-template";

export function dragTemplate(event: DragEvent, id: string): void {
  event.dataTransfer?.setData(TYPE, id);
}

/** Takes a dropped template. Has `data-over` while one is above it. */
export function templateDrop(ondrop: (id: string) => void): Attachment<HTMLElement> {
  return (node) => {
    const over = (event: DragEvent) => {
      if (event.dataTransfer?.types.includes(TYPE)) {
        event.preventDefault();
        node.dataset.over = "";
      }
    };
    const leave = (event: DragEvent) => {
      if (!node.contains(event.relatedTarget as Node | null)) {
        delete node.dataset.over;
      }
    };
    const drop = (event: DragEvent) => {
      const id = event.dataTransfer?.getData(TYPE);
      delete node.dataset.over;
      if (id) {
        event.preventDefault();
        ondrop(id);
      }
    };
    node.addEventListener("dragover", over);
    node.addEventListener("dragleave", leave);
    node.addEventListener("drop", drop);
    return () => {
      node.removeEventListener("dragover", over);
      node.removeEventListener("dragleave", leave);
      node.removeEventListener("drop", drop);
    };
  };
}
