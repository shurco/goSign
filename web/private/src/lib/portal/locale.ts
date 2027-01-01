// The language of the signing page. The choice of the cabinet does not change it: only a choice made
// on the page of this document is stronger than the language of the document.
import { SUPPORTED_LOCALES, type Locale } from "@/i18n/index.svelte";
import { pageStorage } from "@/utils/page-storage";

const supported = (value: string | null | undefined): Locale | null => {
  const code = value?.split("-")[0] ?? "";
  return Object.hasOwn(SUPPORTED_LOCALES, code) ? (code as Locale) : null;
};

/** A name of the choice that does not keep the token of the link in the storage. */
function choiceKey(token: string): string {
  let hash = 2166136261;
  for (const char of token) {
    hash = Math.imul(hash ^ char.codePointAt(0)!, 16777619);
  }
  return `portal.locale.${(hash >>> 0).toString(36)}`;
}

export function pickLocale(token: string, documentLocale?: string): Locale {
  let chosen: string | null = null;
  try {
    chosen = pageStorage()?.getItem(choiceKey(token)) ?? null;
  } catch {
    // No storage: nothing was kept
  }
  return supported(chosen) ?? supported(documentLocale) ?? supported(navigator.language) ?? "en";
}

export function keepLocale(token: string, locale: Locale): void {
  try {
    pageStorage()?.setItem(choiceKey(token), locale);
  } catch {
    // No storage: the choice lasts as long as the page
  }
}
