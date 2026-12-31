// What a run_code step says and shows (P25-01): what the code does, in the
// model's own few words, and, opened, the code itself and what it was given.

export function codeWords(what: unknown): { running: string; asked: string; done: string } {
  const all = typeof what === "string" ? what.replace(/\s+/g, " ").trim().replace(/\.$/, "") : "";
  const w = all.length > 64 ? all.slice(0, 63).trimEnd() + "…" : all;
  return w ? { running: `Running code: ${w}`, asked: `Run code: ${w}`, done: `Ran code: ${w}` } : { running: "Running code", asked: "Run code", done: "Ran code" };
}

/** The code of a run_code call, under what it was given. Empty for any other tool, whose input is shown as it is. */
export function codeOf(tool: string, input: string): string {
  if (tool !== "run_code") return "";
  let args: { code?: unknown; files?: unknown; tools?: unknown };
  try {
    args = JSON.parse(input) ?? {};
  } catch {
    return "";
  }
  if (typeof args.code !== "string") return "";
  const names = (v: unknown) => (Array.isArray(v) ? v.filter((x) => typeof x === "string").join(", ") : "");
  const files = names(args.files), tools = names(args.tools);
  return [files && `// It may read: ${files}`, tools && `// It may use: ${tools}`, args.code.trim()].filter(Boolean).join("\n");
}
