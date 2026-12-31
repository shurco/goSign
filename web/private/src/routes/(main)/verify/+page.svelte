<script lang="ts">
  import { page } from "$app/state";
  import SvgIcon from "@/components/SvgIcon.svelte";
  import { t } from "@/i18n/index.svelte";
  import { ApiError, apiPost, refusalText } from "@/services/api";
  import OwnDocument from "./OwnDocument.svelte";
  import Report from "./Report.svelte";
  import type { FileReport } from "./types";

  const documentID = $derived(page.url.searchParams.get("document"));

  let report = $state<FileReport | null>(null);
  let failure = $state("");
  let checking = $state(false);
  let fileEl = $state<HTMLInputElement | null>(null);

  function refusal(error: unknown): string {
    if (error instanceof ApiError && error.status === 422) {
      return t("verify.damaged");
    }
    if (error instanceof ApiError && error.status === 413) {
      return t("verify.tooLarge");
    }
    return refusalText(error, t("verify.failed"));
  }

  const onChange = async () => {
    const file = fileEl?.files?.[0];
    if (!file) {
      return;
    }
    const formData = new FormData();
    formData.append("document", file);

    checking = true;
    report = null;
    failure = "";
    try {
      report = (await apiPost<FileReport>("/verify/pdf", formData)).data;
    } catch (error) {
      failure = refusal(error);
    } finally {
      checking = false;
    }
  };

  const dragover = (event: DragEvent) => {
    event.preventDefault();
  };

  const drop = (event: DragEvent) => {
    event.preventDefault();
    event.stopPropagation();
    if (event.dataTransfer?.files && event.dataTransfer.files.length > 0 && fileEl) {
      fileEl.files = event.dataTransfer.files;
      onChange();
    }
  };
</script>

<div class="flex max-h-screen w-96 flex-col gap-4 overflow-y-auto py-6">
  {#if documentID}
    <OwnDocument id={documentID} />
  {/if}

  <label
    for="assetsFieldHandle"
    class="relative block h-52 shrink-0 cursor-pointer rounded-md border-2 border-dashed border-[#343434] bg-[#efeae6]/70 hover:bg-[#efeae6]/0"
    ondragover={dragover}
    ondrop={drop}
  >
    <div class="absolute top-0 right-0 bottom-0 left-0 flex items-center justify-center text-center">
      <div class="flex flex-col items-center">
        {#if !checking}
          <span data-target="file-dropzone.icon" class="flex flex-col items-center">
            <SvgIcon name="cloud-upload" class="h-10 w-10" />
            <span class="mb-1 font-medium">{t("verify.title")}</span>
            <span class="text-xs"><span class="font-medium">{t("verify.click")}</span> {t("verify.drop")}</span>
          </span>
        {:else}
          <span data-target="file-dropzone.loading" class="flex flex-col items-center">
            <SvgIcon name="upload" class="h-10 w-10 animate-spin" />
            <span class="mb-1 font-medium">{t("verify.checking")}</span>
          </span>
        {/if}
      </div>

      <input
        id="assetsFieldHandle"
        bind:this={fileEl}
        name="fields[assetsFieldHandle][]"
        class="hidden"
        type="file"
        accept="application/pdf"
        onchange={onChange}
      />
    </div>
  </label>

  {#if failure}
    <div role="alert" class="rounded border-s-4 border-red-500 bg-red-50 p-4 text-sm text-red-700">{failure}</div>
  {:else if report}
    <Report {report} />
  {/if}
</div>
