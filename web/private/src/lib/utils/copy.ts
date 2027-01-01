import { t } from "@/i18n/index.svelte";
import { toast } from "@/ui/toast.svelte";

/** Copies a text and says in a toast whether that worked. */
export async function copyText(text: string): Promise<void> {
  try {
    // There is no clipboard on a page without HTTPS
    await navigator.clipboard.writeText(text);
    toast(t("orgPrefs.copied"));
  } catch {
    toast(t("orgPrefs.copyFailed"), { keep: true });
  }
}
