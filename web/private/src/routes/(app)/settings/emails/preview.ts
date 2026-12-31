/**
 * The preview of an email with example values. The server has no route for it, so this reads the
 * part of the Go templates that it accepts: variables, {{if}} with {{else}}, {{define}} and the
 * place of the text in the frame. A condition other than `.Name` or `not .Name` counts as true.
 */

/** `content` goes where the text has {{template "content" .}}. An unknown variable stays as written. */
export function fill(text: string, values: Record<string, string>, content = ""): string {
  const open: { show: boolean; done: boolean }[] = [];
  const holds = (words: string[]): boolean => {
    const not = words[0] === "not";
    const [name, more] = not ? words.slice(1) : words;
    return more !== undefined || !name?.startsWith(".") || !!values[name.slice(1)] !== not;
  };

  let result = "";
  text.split(/(\{\{[\s\S]*?\}\})/).forEach((part, index) => {
    const visible = open.every((block) => block.show);
    if (index % 2 === 0) {
      result += visible ? part : "";
      return;
    }
    const action = part.slice(2, -2).replace(/^-|-$/g, "").trim();
    const [word, ...rest] = action.split(/\s+/);
    if (word === "if") {
      const yes = holds(rest);
      open.push({ show: yes, done: yes });
    } else if (word === "define") {
      open.push({ show: true, done: true });
    } else if (word === "else") {
      const block = open.at(-1);
      if (block) {
        block.show = !block.done && (rest[0] !== "if" || holds(rest.slice(1)));
        block.done ||= block.show;
      }
    } else if (word === "end") {
      open.pop();
    } else if (visible) {
      result += word === "template" ? content : action.startsWith(".") ? (values[action.slice(1)] ?? part) : part;
    }
  });
  return result;
}

const escape = (text: string): string => text.replace(/[&<>"']/g, (character) => `&#${character.charCodeAt(0)};`);

/**
 * The email as a document for a sandboxed frame. The template is written by a person, so nothing in
 * it may run or load more than pictures.
 */
export function emailPage(frame: string, content: string, values: Record<string, string>): string {
  const safe = Object.fromEntries(Object.entries(values).map(([name, value]) => [name, escape(value)]));
  const policy = "default-src 'none'; style-src 'unsafe-inline'; img-src data: https:";
  return `<meta http-equiv="Content-Security-Policy" content="${policy}">${fill(frame, safe, fill(content, safe))}`;
}
