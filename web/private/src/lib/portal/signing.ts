// What the signer has made for one signature field. It lives in the memory of the tab only.
import type { Field, SignMethod } from "@/editor/form";
import { SIGN_METHODS } from "@/editor/form";
import { initialsOf, type Strokes } from "./stroke";

export interface Signing {
  method: SignMethod;
  strokes: Strokes;
  typed: string;
  upload: string;
  /** How often "Next" has met a drawing that is too small */
  tries: number;
}

export function methodsOf(field: Field): readonly SignMethod[] {
  return field.look.methods.length ? field.look.methods : SIGN_METHODS;
}

export function newSigning(field: Field, name: string): Signing {
  const typed = field.type === "initials" ? initialsOf(name) : name;
  return { method: methodsOf(field)[0], strokes: { width: 0, lines: [] }, typed, upload: "", tries: 0 };
}
