// Lightweight i18n replacement for vue-i18n, driven by Svelte 5 runes.
// Message format is identical to the previous setup: nested JSON with
// `{name}` named interpolation. A key with plural forms holds an object, see t().

import { pageStorage } from "@/utils/page-storage";

// Supported UI languages (7 total)
export const SUPPORTED_LOCALES = {
  en: "English",
  ru: "Русский",
  es: "Español",
  fr: "Français",
  de: "Deutsch",
  it: "Italiano",
  pt: "Português"
} as const;

export type Locale = keyof typeof SUPPORTED_LOCALES;

type MessageTree = { [key: string]: string | MessageTree };

/** The language kept by the cabinet. A blocked storage throws on any access, also on `typeof`. */
function storedLocale(): string | null {
  try {
    return pageStorage()?.getItem("locale") ?? null;
  } catch {
    return null;
  }
}

// Auto-detect user locale
function detectLocale(): Locale {
  const stored = storedLocale();
  if (stored && stored in SUPPORTED_LOCALES) {
    return stored as Locale;
  }

  if (typeof navigator !== "undefined") {
    const browser = navigator.language.split("-")[0];
    if (browser in SUPPORTED_LOCALES) {
      return browser as Locale;
    }
  }

  return "en";
}

// Load messages eagerly (same as previous import.meta.glob setup)
export const messages: Record<string, MessageTree> = {};

const localeModules = import.meta.glob("./locales/*.json", { eager: true });
for (const path in localeModules) {
  const locale = path.match(/\/([^/]+)\.json$/)?.[1];
  if (locale) {
    messages[locale] = ((localeModules[path] as { default?: MessageTree }).default ||
      localeModules[path]) as MessageTree;
  }
}

const i18nState = $state({ locale: detectLocale() });

export function getLocale(): Locale {
  return i18nState.locale;
}

/** Shows the texts in a language without keeping it: the signing page has a choice of its own. */
export function showLocale(locale: Locale): void {
  i18nState.locale = locale;
}

export function setLocale(locale: Locale): void {
  showLocale(locale);
  try {
    pageStorage()?.setItem("locale", locale);
  } catch {
    // No storage: the choice lasts as long as the page
  }
}

/** Text of a key in one language. With plural forms, the one that the language uses for `count`. */
function resolveKey(locale: string, key: string, count?: unknown): string | undefined {
  let node: string | MessageTree | undefined = messages[locale];
  for (const part of key.split(".")) {
    if (typeof node !== "object" || node === null) {
      return undefined;
    }
    node = node[part];
  }
  if (typeof node !== "object") {
    return node;
  }
  if (typeof node.other !== "string") {
    return undefined; // a namespace
  }
  if (typeof count !== "number") {
    return node.other;
  }
  const form = node[new Intl.PluralRules(locale).select(count)];
  return (typeof form === "string" ? form : node.other).replaceAll(
    "{count}",
    new Intl.NumberFormat(locale).format(count)
  );
}

function interpolate(message: string, params?: Record<string, unknown>): string {
  if (!params) {
    return message;
  }
  return message.replace(/\{(\w+)\}/g, (match, name: string) =>
    params[name] !== undefined ? String(params[name]) : match
  );
}

/**
 * Translate a key with optional named params, e.g. t("common.save") or
 * t("templates.deleteConfirm", { name }). Falls back to English, then to the key.
 *
 * A key with plural forms holds an object with the forms of `Intl.PluralRules`:
 * `"files": { "one": "{count} file", "other": "{count} files" }`, read with t("files", { count }).
 */
export function t(key: string, params?: Record<string, unknown>): string {
  const message = resolveKey(i18nState.locale, key, params?.count) ?? resolveKey("en", key, params?.count);
  if (message === undefined) {
    return key;
  }
  return interpolate(message, params);
}

/** Check whether a translation key exists in the active (or fallback) locale. */
export function te(key: string): boolean {
  return resolveKey(i18nState.locale, key) !== undefined || resolveKey("en", key) !== undefined;
}

const datetimeFormats: Record<string, Intl.DateTimeFormatOptions> = {
  short: { year: "numeric", month: "short", day: "numeric" },
  long: {
    year: "numeric",
    month: "long",
    day: "numeric",
    weekday: "long",
    hour: "numeric",
    minute: "numeric"
  }
};

/** Format a date using the active locale ("short" | "long"). */
export function d(value: Date | number | string, format: "short" | "long" = "short"): string {
  // eslint-disable-next-line svelte/prefer-svelte-reactivity -- transient local value, never stored in reactive state
  const date = value instanceof Date ? value : new Date(value);
  if (Number.isNaN(date.getTime())) {
    return "";
  }
  return new Intl.DateTimeFormat(i18nState.locale, datetimeFormats[format]).format(date);
}
