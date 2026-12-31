<!-- A picture, a stamp or a file: from the camera or from the files of the device. -->
<script lang="ts">
  import type { Field } from "@/editor/form";
  import { getLocale, t } from "@/i18n/index.svelte";
  import FileDrop from "@/ui/FileDrop.svelte";
  import { dataSize, readPicture } from "../picture";
  import type { UploadedFile } from "../requests";
  import type { Upload } from "../uploads.svelte";

  interface Props {
    field: Field;
    value: unknown;
    onvalue: (v: string) => void;
    /** Sends a file of a "file" field to the server */
    onfile: (file: File) => void;
    upload?: Upload;
  }

  let { field, value, onvalue, onfile, upload = {} }: Props = $props();

  const isFile = $derived(field.type === "file");
  const uploaded = $derived(isFile && value ? (value as UploadedFile) : null);
  const picture = $derived(!isFile && typeof value === "string" ? value : "");
  let name = $state("");
  let unreadable = $state(false);

  const sizeText = (bytes: number) =>
    new Intl.NumberFormat(getLocale(), { style: "unit", unit: "kilobyte", maximumFractionDigits: 0 }).format(
      Math.max(1, bytes / 1024)
    );

  async function take(file: File): Promise<void> {
    unreadable = false;
    if (isFile) {
      onfile(file);
      return;
    }
    try {
      onvalue(await readPicture(file));
      name = file.name;
    } catch {
      unreadable = true;
    }
  }

  const label = $derived.by(() => {
    if (value) {
      return t("portal.file.replace");
    }
    return isFile ? t("portal.file.choose") : t("portal.file.choosePicture");
  });
</script>

{#if picture}
  <img src={picture} alt="" />
  <p>{name} {sizeText(dataSize(picture))}</p>
{:else if uploaded}
  <p>{uploaded.name} {uploaded.size ? sizeText(uploaded.size) : ""}</p>
{/if}
{#if upload.progress !== undefined}
  <label>{t("portal.file.sending")} <progress max="1" value={upload.progress}></progress></label>
{/if}
<FileDrop accept={isFile ? ".pdf,.jpg,.jpeg,.png" : "image/*"} {label} onfile={take} />
<p role="alert">{unreadable ? t("portal.file.unreadable") : (upload.error ?? "")}</p>

<style>
  img {
    max-width: 100%;
    max-height: 200px;
    align-self: flex-start;
    background: var(--paper);
  }
  progress {
    width: 100%;
    accent-color: var(--on-band);
  }
</style>
