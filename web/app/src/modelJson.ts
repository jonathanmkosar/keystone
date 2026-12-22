// Models and keys, Paste JSON (decision 1087): what a pasted text holds,
// one model's entry or several, before anything is sent. The server checks
// each entry as it checks the form's; here a text is only taken apart, so a
// slip is said before a model is added. ModelPaste.tsx draws it.
//
// This file imports nothing but types, so Node's own test runner runs it as
// it is (decision 0501): web/app/test/modelJson.test.ts.

import type { ModelEntry } from "./api";

export type Pasted = { entries: ModelEntry[]; problem: string };

const none = (problem: string): Pasted => ({ entries: [], problem });

/** The top-level values of a text that holds several, one after another. */
function pieces(text: string): string[] {
  const out: string[] = [];
  let depth = 0;
  let start = -1;
  let quoted = false;
  for (let i = 0; i < text.length; i++) {
    const c = text[i];
    if (quoted) {
      if (c === "\\") i++;
      else if (c === '"') quoted = false;
      continue;
    }
    if (c === '"') quoted = true;
    else if (c === "{" || c === "[") {
      if (depth === 0) start = i;
      depth++;
    } else if (c === "}" || c === "]") {
      depth--;
      if (depth === 0 && start >= 0) {
        out.push(text.slice(start, i + 1));
        start = -1;
      }
      if (depth < 0) return [];
    }
  }
  return depth === 0 && !quoted ? out : [];
}

/** Reads a text as JSON: whole, or as several values with nothing but commas and space between. */
function values(text: string): unknown[] | null {
  try {
    return [JSON.parse(text)];
  } catch {
    // Not one value.
  }
  const found = pieces(text);
  let rest = text;
  for (const p of found) rest = rest.replace(p, () => "");
  if (found.length === 0 || /[^\s,]/.test(rest)) return null;
  try {
    return found.map((p) => JSON.parse(p) as unknown);
  } catch {
    return null;
  }
}

/**
 * What a pasted text holds. It takes one entry, a list of them, a
 * {"models": [...]} or several one after another, with or without the marks
 * of a code block, and with the curly quotes a phone types. The problem
 * never repeats the text, in case a key was pasted.
 */
export function parseModels(raw: string): Pasted {
  const text = raw.replace(/^\s*```[a-z]*\s*$/gim, "").trim();
  if (text === "") return none("");
  const read = values(text) ?? values(text.replace(/[\u201c\u201d\u201e]/g, '"'));
  if (read === null) return none("This is not JSON yet. Copy the whole block, from the first { to the last }.");

  const list = read.flatMap((v) => {
    if (Array.isArray(v)) return v as unknown[];
    const inner = (v as { models?: unknown } | null)?.models;
    return Array.isArray(inner) ? (inner as unknown[]) : [v];
  });
  if (list.length === 0) return none("There is no model in it.");

  const seen = new Set<string>();
  for (const [i, v] of list.entries()) {
    const which = list.length === 1 ? "The model" : `Model ${i + 1}`;
    if (typeof v !== "object" || v === null || Array.isArray(v)) return none(`${which} is not an object with a name.`);
    const name = (v as { name?: unknown }).name;
    if (typeof name !== "string" || name.trim() === "") return none(`${which} has no "name".`);
    if (seen.has(name)) return none(`${which} has the same name as another one here.`);
    seen.add(name);
  }
  return { entries: list as ModelEntry[], problem: "" };
}

/** The button's words: how many it adds. */
export function pasteButton(count: number): string {
  return count > 1 ? `Add ${count} models` : "Add the model";
}

/** What an entry is called on the screen: its label, or its name when it has none. */
export function entryTitle(e: ModelEntry): string {
  return typeof e.label === "string" && e.label.trim() !== "" ? e.label : e.name;
}

/** An example for the empty box. Every name in it is invented. */
export const pasteExample = `{
  "name": "example-large",
  "label": "Example Large",
  "adapter": "anthropic",
  "endpoint": "https://api.provider-one.example",
  "provider_model": "example-large-1",
  "key": "provider.example",
  "context_window": 200000,
  "output_limit": 16000,
  "capabilities": ["tools", "vision"],
  "price": {"input": 3, "output": 15},
  "class": "hosted"
}`;
