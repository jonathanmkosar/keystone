// Models and keys, a model's row in plain words (decision 1016): the small
// tag that says where it runs, the sentences under its name (where it runs,
// then what it costs), what is
// said on the row when its key is missing, and the facts behind Details.
// Settings.tsx draws them.
//
// Each sentence is held to the registry's own meaning of a class
// (internal/models/models.go): local is this machine or the home network,
// and the registry refuses a local entry whose endpoint is anywhere else;
// hosted is run by someone else and is never sent content from a sensitive
// space (fixed rule 3); trusted is not local, and is sent it. Only a local
// model is ever said to keep what it is sent at home.
//
// This file imports nothing but types, so Node's own test runner runs it as
// it is (decision 0501): web/app/test/modelWords.test.ts.

import type { Provider, RegisteredModel } from "./api";

/** The choice in a list of providers for one it does not name. No provider's name is ever empty or this. */
export const otherProvider = "other";

/** What each ability means, beside its tick. */
export const abilityNotes: Record<string, string> = {
  tools: "Uses Keystone's tools, such as search and memory.",
  vision: "Reads pictures and photos.",
  files: "Reads PDFs and other files.",
  thinking: "Thinks before it answers, at a level you pick.",
  embedding: "Turns pages into numbers for search by meaning. It does not chat.",
  decision: "Only makes Keystone's small decisions, such as which model answers. It does not chat.",
};

/** The abilities a model has alone: one made for search or for decisions does nothing else. */
const alone = ["embedding", "decision"];

/** The abilities after one tick: one that stands alone takes the others off, and a chat's takes that one off. */
export function tickAbility(caps: string[], ability: string, on: boolean): string[] {
  const rest = caps.filter((c) => c !== ability);
  if (!on) return rest;
  if (alone.includes(ability)) return [ability];
  return [...rest.filter((c) => !alone.includes(c)), ability];
}

/** The provider an adapter and an endpoint are, or nothing when the list has none. */
export function providerOf(providers: Provider[], adapter: string, endpoint: string): Provider | undefined {
  const plain = (address: string) => address.trim().replace(/\/+$/, "");
  return providers.find((p) => p.adapter === adapter && plain(p.endpoint) === plain(endpoint));
}

/** The small tag on a row. The stylesheet sets it in capitals. */
export type WhereTag = {
  word: string;
  /** Only a local model runs at home, and only its tag is green. */
  home: boolean;
};

/** Where a model of a class runs. Hosted and trusted are both "cloud", as Photo size calls them. */
export function whereTag(cls: string): WhereTag {
  if (cls === "local") return { word: "Local", home: true };
  if (cls === "hosted") return { word: "Cloud", home: false };
  if (cls === "trusted") return { word: "Cloud, trusted", home: false };
  return { word: cls === "" ? "Unknown" : cls, home: false };
}

/**
 * The one sentence under a model's name: where it runs and where what it is
 * sent goes. inProcess is the adapter that runs inside Keystone, which the
 * registry allows only as local.
 */
export function whereSentence(cls: string, inProcess = false): string {
  if (cls === "local") {
    return inProcess ? "Runs inside Keystone itself. Nothing you send it leaves the house." : "Runs at home. Nothing you send it leaves the house.";
  }
  if (cls === "hosted") return "Someone else runs it. What you send it leaves the house, and nothing from a sensitive space is ever sent to it.";
  if (cls === "trusted") return "Someone else runs it, and it is marked trusted. What you send it leaves the house, content from sensitive spaces included.";
  return "Keystone does not know where it runs. Take what you send it to leave the house.";
}

/** Dollars as a person reads them: "$3", "$0.25", "$0.08". */
export function dollars(n: number): string {
  if (!(n > 0)) return "$0";
  return n >= 1 ? `$${n.toLocaleString("en-US", { maximumFractionDigits: 2 })}` : `$${n.toLocaleString("en-US", { maximumSignificantDigits: 2 })}`;
}

/**
 * The row's second sentence: what the model costs, from the registry's
 * price, in dollars for a million tokens. A model with no price, as a local
 * one usually is, says so.
 */
export function priceSentence(price: RegisteredModel["entry"]["price"] | undefined): string {
  const input = price?.input ?? 0;
  const output = price?.output ?? 0;
  if (!(input > 0) && !(output > 0)) return "No cost is counted for it.";
  if (!(output > 0)) return `Costs about ${dollars(input)} for a million tokens in.`;
  if (!(input > 0)) return `Costs about ${dollars(output)} for a million tokens out.`;
  return `Costs about ${dollars(input)} for a million tokens in, ${dollars(output)} for a million out.`;
}

/** What a row says in the error colour when the model cannot answer as it is set up: its key is named and not stored. */
export function keyWarning(m: RegisteredModel): string {
  const key = m.entry.key ?? "";
  if (key === "" || m.key_present) return "";
  return `Its key, ${key}, is not stored, so it cannot answer. Store it under Keys.`;
}

/** One line of Details: a fact's name and its value. */
export type Detail = {
  label: string;
  value: string;
  /** A name a setup file holds, shown in the mono face. */
  mono?: boolean;
  /** Something is wrong with it, such as a key that is not stored. */
  bad?: boolean;
};

/**
 * The technical facts behind Details, in the order they are shown. nameOf
 * gives a thinking level's plain name among the levels the model takes
 * (levelName in thinkingWords.ts).
 */
export function modelDetails(m: RegisteredModel, nameOf: (level: string, levels: readonly string[]) => string): Detail[] {
  const e = m.entry;
  const out: Detail[] = [{ label: "Name in setup files", value: e.name, mono: true }, { label: "Adapter", value: e.adapter }];
  if (e.provider_model) out.push({ label: "Provider's model", value: e.provider_model, mono: true });
  if (e.endpoint) out.push({ label: "Address", value: e.endpoint, mono: true });
  out.push({ label: "Context size", value: `${e.context_window.toLocaleString("en-US")} tokens` });
  out.push({ label: "Longest reply", value: `${e.output_limit.toLocaleString("en-US")} tokens` });
  out.push({ label: "Price", value: priceDetail(e.price) });
  out.push({ label: "Thinking", value: thinkingWords(m, nameOf) });
  const key = e.key ?? "";
  if (key === "") out.push({ label: "Key", value: "None needed" });
  else if (m.key_present) out.push({ label: "Key", value: `${key}, stored` });
  else out.push({ label: "Key", value: `${key}, not stored`, bad: true });
  return out;
}

/** The price as Details says it: each part the registry holds, in dollars for a million tokens. */
function priceDetail(price: RegisteredModel["entry"]["price"] | undefined): string {
  const parts: string[] = [];
  if ((price?.input ?? 0) > 0) parts.push(`${dollars(price?.input ?? 0)} in`);
  if ((price?.output ?? 0) > 0) parts.push(`${dollars(price?.output ?? 0)} out`);
  if ((price?.cache_read ?? 0) > 0) parts.push(`${dollars(price?.cache_read ?? 0)} read from the cache`);
  if ((price?.cache_write ?? 0) > 0) parts.push(`${dollars(price?.cache_write ?? 0)} written to the cache`);
  return parts.length === 0 ? "None set" : `${parts.join(", ")}, for a million tokens`;
}

/** The levels a person may pick for the model: the route's own list, which is the entry's or its adapter's default. */
function thinkingWords(m: RegisteredModel, nameOf: (level: string, levels: readonly string[]) => string): string {
  const levels = m.thinking_levels ?? m.entry.thinking_levels ?? [];
  if (levels.length > 0) return levels.map((l) => nameOf(l, levels)).join(", ");
  return (m.entry.capabilities ?? []).includes("thinking") ? "No levels to pick: it thinks as it does by default" : "None";
}
