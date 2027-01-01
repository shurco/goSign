import { describe, expect, it } from "vitest";
import { categoryOptions } from "@/components/templates/view";
import { SUPPORTED_LOCALES, messages } from "../index.svelte";
import page from "../../../app.html?raw";

type Forms = Record<string, string>;
type Message = string | Forms;

const isPlural = (node: object): node is Forms => typeof (node as Forms).other === "string";

/** Every message of a file by its full key. A message with plural forms is one message. */
function flatten(tree: object, prefix = ""): Map<string, Message> {
  const found = new Map<string, Message>();
  for (const [key, node] of Object.entries(tree)) {
    if (typeof node === "string" || isPlural(node)) {
      found.set(prefix + key, node);
    } else {
      flatten(node, `${prefix}${key}.`).forEach((message, name) => found.set(name, message));
    }
  }
  return found;
}

/** Names in braces. The form "one" may leave the number out, so all forms count together. */
function placeholders(message: Message): string[] {
  const text = typeof message === "string" ? message : Object.values(message).join(" ");
  return [...new Set([...text.matchAll(/\{(\w+)\}/g)].map(([, name]) => name))].sort();
}

const english = flatten(messages.en);

it("has a file for every language of the interface and no other", () => {
  expect(Object.keys(messages).sort()).toEqual(Object.keys(SUPPORTED_LOCALES).sort());
});

describe.each(Object.keys(SUPPORTED_LOCALES))("%s", (locale) => {
  const own = flatten(messages[locale]);

  it("has the namespaces and the keys of English", () => {
    expect(Object.keys(messages[locale]).sort()).toEqual(Object.keys(messages.en).sort());
    expect([...own.keys()].sort()).toEqual([...english.keys()].sort());
  });

  it("has the placeholders of English", () => {
    const different = [...own].filter(
      ([key, message]) => placeholders(message).join() !== placeholders(english.get(key) ?? "").join()
    );
    expect(different.map(([key]) => key)).toEqual([]);
  });

  it("has exactly the plural forms of its language, each with a text", () => {
    const needed = new Intl.PluralRules(locale).resolvedOptions().pluralCategories.toSorted().join();
    const wrong = [...own].filter(([key, message]) => {
      const plural = typeof message !== "string";
      return (
        plural !== (typeof english.get(key) !== "string") ||
        (plural && (Object.keys(message).sort().join() !== needed || Object.values(message).some((text) => !text)))
      );
    });
    expect(wrong.map(([key]) => key)).toEqual([]);
  });
});

describe("the keys the code reads", () => {
  /** The code of the application, without its tests and without i18n itself */
  const sources = Object.values(
    import.meta.glob(["/src/**/*.{svelte,ts}", "!/src/**/__tests__/**", "!/src/lib/i18n/**"], {
      query: "?raw",
      import: "default",
      eager: true
    }) as Record<string, string>
  ).join("\n");

  /** What the computed part of a key can be, where not every key under its start is meant */
  const categories = categoryOptions().map(({ value }) => value);
  const COMPUTED: Record<string, string[]> = {
    "templates.${value}": categories,
    "templates.${found.value}": categories,
    "invite.${view}": ["alreadyMember", "signInAgain"],
    "orgPrefs.events.${event}": ["\\w+\\.\\w+"], // the name of an event has a dot
    "verify.rows.${row.key}": ["\\w+\\.\\w+"], // the key of a row is "group.state"
    "verify.rows.${row.key}Hint": ["\\w+\\.\\w+"],
    "portal.locale.${(hash >>> 0).toString(36)}": [], // a name in localStorage, not a message
    "errors.csv": [], // the name of a downloaded file, not a message
    "brand.manage": [], // the names of rights (utils/can.ts), not messages
    "embed.manage": []
  };

  // The argument of t() and te(), and every other text that starts like a key: many wait in tables
  const namespaces = Object.keys(messages.en).join("|");
  const references = new Set(
    [
      ...sources.matchAll(/\bte?\(\s*(["'])([\w.]+)\1/g),
      ...sources.matchAll(new RegExp(`(["'\`])((?:${namespaces})\\.(?:\\$\\{[^}]*\\}|[\\w.])+)\\1`, "g"))
    ].map(([, , reference]) => reference)
  );

  /** A pattern for each key that a reference can stand for */
  function expand(reference: string): RegExp[] {
    const parts = reference.split(/\$\{[^}]*\}/);
    const [computed = ""] = reference.match(/\$\{[^}]*\}/) ?? [];
    // `${a ? "x" : "y"}` says itself what it can be
    const written = [...computed.matchAll(/[?:]\s*"(\w+)"/g)].map(([, word]) => word);
    const words = COMPUTED[reference] ?? (written.length ? written : ["[^.]+"]);
    return words.map((word) => new RegExp(`^${parts.map((part) => part.replaceAll(".", "\\.")).join(word)}$`));
  }

  const patterns = [...references].map((reference) => ({ reference, expanded: expand(reference) }));
  const keys = [...english.keys()];

  it("are all in the files", () => {
    const missing = patterns.filter(({ expanded }) => expanded.some((pattern) => !keys.some((k) => pattern.test(k))));
    expect(missing.map(({ reference }) => reference)).toEqual([]);
  });

  it("are all the keys of the files", () => {
    const unread = keys.filter((key) => !patterns.some(({ expanded }) => expanded.some((p) => p.test(key))));
    expect(unread).toEqual([]);
  });
});

// The browser takes it before the application says the language, and offers to translate a Russian page from English
it("leaves the language of the page to the application", () => {
  expect(page).toMatch(/<html>/);
});
