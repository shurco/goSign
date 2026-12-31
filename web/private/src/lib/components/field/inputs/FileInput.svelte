<script lang="ts">
  import FileDropZone from "@/components/ui/FileDropZone.svelte";

  interface Props {
    value?: string;
    type?: "file" | "image";
    disabled?: boolean;
    error?: string;
    /** Sends a chosen file to the server, false if it is refused. Without it the value is the name of the file. */
    upload?: (file: File) => Promise<boolean>;
    onBlur?: () => void;
  }

  let { value = $bindable(""), type = "file", disabled = false, error = "", upload, onBlur }: Props = $props();

  let selectedFileName = $state("");

  // The server takes only these types for a file that it keeps.
  const accept = $derived(type === "image" ? "image/*" : upload ? ".pdf,image/jpeg,image/png" : undefined);

  $effect(() => {
    if (!value || value === "") {
      selectedFileName = "";
    } else if (upload) {
      selectedFileName = value; // the name of the file that the server has
    }
  });

  function handleFileChange(file: File): void {
    selectedFileName = file.name;

    if (type === "image") {
      const reader = new FileReader();
      reader.onload = (e) => {
        const result = e.target?.result as string;
        if (result) {
          value = result;
        }
        onBlur?.();
      };
      reader.readAsDataURL(file);
    } else if (upload) {
      void upload(file).then((sent) => {
        if (!sent) {
          selectedFileName = value;
        }
        onBlur?.();
      });
    } else {
      value = file.name;
      onBlur?.();
    }
  }

  function handleClear(): void {
    selectedFileName = "";
    value = "";
    onBlur?.();
  }
</script>

<div class="field-input-wrapper">
  <FileDropZone
    {accept}
    {disabled}
    selectedLabel={selectedFileName}
    onChange={handleFileChange}
    onClear={handleClear}
  />
  {#if type === "image" && value}
    <div class="mt-2 rounded-md border border-[var(--color-base-300)] bg-[--color-base-100] p-2">
      <img src={value} alt="" class="max-h-32 w-full object-contain" />
    </div>
  {/if}
  {#if error}
    <div class="mt-2 text-sm text-[var(--color-error)]">{error}</div>
  {/if}
</div>
