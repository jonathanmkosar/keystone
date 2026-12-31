// What the Backups page says (P13-06). Its test reads it as it is, so it
// imports nothing.

/** How nightly backups stand, as the server says it. */
export type Backups = {
  on: boolean;
  folder: string;
  keySet: boolean;
  at: string;
  keep: number;
  running: boolean;
  made: string;
  problem: string;
  files: number;
  bytes: number;
};

export function backupsFrom(data: unknown): Backups {
  const d = (data ?? {}) as Record<string, unknown>;
  const text = (v: unknown) => (typeof v === "string" ? v : "");
  const count = (v: unknown) => (typeof v === "number" ? v : 0);
  const problem = text(d.problem);
  return {
    on: d.on === true,
    folder: text(d.folder),
    keySet: d.key_set === true,
    at: text(d.at),
    keep: count(d.keep),
    running: d.running === true,
    made: text(d.made),
    problem: problem && problem.charAt(0).toUpperCase() + problem.slice(1).replace(/\.$/, "") + ".",
    files: count(d.files),
    bytes: count(d.bytes),
  };
}

/** One short line: off and what is missing, or when it was last made. */
export function howItStands(b: Backups): string {
  if (b.running) return "Backing up now";
  if (!b.folder && !b.keySet) return "Off: name a folder and make the key";
  if (!b.folder) return "Off: name a folder";
  if (!b.keySet) return "Off: make the key";
  if (b.problem) return "The last backup failed";
  if (!b.made) return "On: the first is made within a minute";
  const at = new Date(b.made);
  return "On: last made " + at.toLocaleDateString(undefined, { month: "short", day: "numeric" }) + ", " + at.toLocaleTimeString(undefined, { hour: "numeric", minute: "2-digit" });
}

/** How many files are there, and their size. */
export function inTheFolder(b: Backups): string {
  const mb = b.bytes / (1024 * 1024);
  const size = mb >= 1024 ? (mb / 1024).toFixed(1) + " GB" : mb >= 10 ? Math.round(mb) + " MB" : Math.max(0.1, mb).toFixed(1) + " MB";
  return `${b.files} ${b.files === 1 ? "file" : "files"} in the folder, ${size}.`;
}
