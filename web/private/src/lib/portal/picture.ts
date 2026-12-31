// Pictures of the signer: a data URL of a PNG or a JPEG of at most 1 MB.

export const MAX_PICTURE = 1 << 20;
const MAX_SIDE = 2000;

/** Bytes of the file inside a data URL. */
export function dataSize(url: string): number {
  const data = url.slice(url.indexOf(",") + 1);
  const padding = data.endsWith("==") ? 2 : data.endsWith("=") ? 1 : 0;
  return Math.floor((data.length * 3) / 4) - padding;
}

function readUrl(file: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(reader.result as string);
    reader.onerror = () => reject(reader.error);
    reader.readAsDataURL(file);
  });
}

function draw(bitmap: ImageBitmap, side: number, type: string): string {
  const scale = Math.min(1, side / Math.max(bitmap.width, bitmap.height));
  const canvas = document.createElement("canvas");
  canvas.width = Math.max(1, Math.round(bitmap.width * scale));
  canvas.height = Math.max(1, Math.round(bitmap.height * scale));
  const context = canvas.getContext("2d")!;
  if (type === "image/jpeg") {
    context.fillStyle = "white"; // JPEG has no transparency
    context.fillRect(0, 0, canvas.width, canvas.height);
  }
  context.drawImage(bitmap, 0, 0, canvas.width, canvas.height);
  return canvas.toDataURL(type, 0.85);
}

/** Makes a large picture smaller. Throws if the browser cannot read the format. */
export async function readPicture(file: File): Promise<string> {
  const bitmap = await createImageBitmap(file);
  const accepted = file.type === "image/png" || file.type === "image/jpeg";
  if (accepted && file.size <= MAX_PICTURE && Math.max(bitmap.width, bitmap.height) <= MAX_SIDE) {
    return readUrl(file);
  }
  let type = file.type === "image/png" ? "image/png" : "image/jpeg";
  let side = MAX_SIDE;
  let url = draw(bitmap, side, type);
  while (dataSize(url) > MAX_PICTURE) {
    if (type === "image/png") {
      type = "image/jpeg";
    } else {
      side = Math.round(side * 0.7);
    }
    url = draw(bitmap, side, type);
  }
  return url;
}
