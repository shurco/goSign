/** Hands a file to the browser as a download. */
export function saveFile(file: Blob, name: string): void {
  const link = document.createElement("a");
  link.href = URL.createObjectURL(file);
  link.download = `${name.replace(/[\\/:*?"<>|]/g, "_")}.pdf`;
  link.click();
  // Some browsers read the file after the click has returned
  setTimeout(() => URL.revokeObjectURL(link.href), 60_000);
}
