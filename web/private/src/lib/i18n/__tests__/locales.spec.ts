import { describe, expect, it } from "vitest";
import { SUPPORTED_LOCALES, messages } from "../index.svelte";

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
