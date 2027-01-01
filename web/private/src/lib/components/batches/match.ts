// Columns with clear names map themselves. The server suggests nothing, so this is all of it.

import { hasManyRoles, type Target } from "./batches";

/** What people call the columns of contacts, in the languages of the interface. */
const SYNONYMS: Record<string, string[]> = {
  signer_name: [
    "name",
    "full name",
    "fio",
    "фио",
    "ф и о",
    "имя",
    "фамилия имя отчество",
    "nombre",
    "nombre completo",
    "nombre y apellidos",
    "nom",
    "nom complet",
    "nom et prénom",
    "vollständiger name",
    "nome",
    "nome completo",
    "nome e cognome"
  ],
  signer_email: [
    "email",
    "e mail",
    "mail",
    "email address",
    "почта",
    "эл почта",
    "электронная почта",
    "адрес почты",
    "correo",
    "correo electrónico",
    "courriel",
    "adresse e mail",
    "e mail adresse",
    "posta elettronica"
  ],
  signer_phone: ["phone", "telephone", "mobile", "телефон", "téléphone", "teléfono", "telefono", "telefone", "telefon"]
};

/** Case, accents and punctuation do not tell two names apart: "Дата приёма" is "дата_приема". */
const plain = (text: string): string =>
  text
    .normalize("NFD")
    .replace(/\p{M}/gu, "")
    .toLowerCase()
    .replace(/[^\p{L}\p{N}]+/gu, " ")
    .trim();

/** The names that a column of a target can have. */
function namesOf(target: Target, manyRoles: boolean): string[] {
  const synonyms = SYNONYMS[target.type];
  if (!target.key.startsWith("signer.") || !synonyms) {
    return target.name ? [target.name, `${target.role} ${target.name}`] : [];
  }
  const withRole = synonyms.flatMap((word) => [`${target.role} ${word}`, `${word} ${target.role}`]);
  // With two signers a column "Email" is nobody's
  const alone = manyRoles ? [] : synonyms;
  return [...(target.type === "signer_name" ? [target.role] : []), ...withRole, ...alone];
}

/** The column of each target that one has a clear name for, by the key of the target. */
export function suggestMapping(targets: readonly Target[], columns: readonly string[]): Record<string, number> {
  const manyRoles = hasManyRoles(targets);
  const headers = columns.map(plain);
  const mapping: Record<string, number> = {};
  for (const target of targets) {
    const names = new Set(namesOf(target, manyRoles).map(plain));
    names.delete("");
    const column = headers.findIndex((header) => names.has(header));
    if (column >= 0) {
      mapping[target.key] = column;
    }
  }
  return mapping;
}
