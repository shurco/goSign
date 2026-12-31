/** Opens a dialog as a modal one while it is on the screen: for `{@attach}`. */
export function openModal(dialog: HTMLDialogElement): () => void {
  dialog.showModal();
  return () => dialog.close();
}
