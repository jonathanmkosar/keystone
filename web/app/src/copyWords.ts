// The plain parts of a copy of a whole memory (P28-01): how a sealed one is
// known, and the words of the card. No imports, so its test runs them as
// they are.

/** The shortest passphrase the card takes. The server holds the rule itself. */
export const passphraseLeast = 12;

/** Whether a file starts as a sealed copy does: KSB1. */
export function sealedStart(start: Uint8Array): boolean {
  return start.length >= 4 && start[0] === 0x4b && start[1] === 0x53 && start[2] === 0x42 && start[3] === 0x31;
}

/** Bytes as base64, in pieces small enough for one call. */
export function base64(bytes: Uint8Array): string {
  let text = "";
  for (let i = 0; i < bytes.length; i += 0x8000) text += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
  return btoa(text);
}

/** The name the server gave the file, or a plain one. */
export function savedName(disposition: string | null, sealed: boolean): string {
  const name = /filename="?([A-Za-z0-9][A-Za-z0-9._-]*)"?(?:;|$)/.exec(disposition ?? "")?.[1];
  return name ?? (sealed ? "keystone-memory.ksmem" : "keystone-memory.mem.zip");
}

/** What is still wrong with a passphrase, or nothing. */
export function passphraseWrong(passphrase: string): string {
  const n = [...passphrase].length;
  return n >= passphraseLeast ? "" : `At least ${passphraseLeast} characters.`;
}

export const copyWords = {
  title: "Save a copy",
  short: "Everything Keystone remembers, in one sealed file.",
  points: [
    "It holds every page, every fact and what replaced it, your groups with their marks, and your profile.",
    "Nothing keeps the passphrase. Without it the file cannot be opened.",
    "What you asked Keystone to forget is not in it.",
    "It is in the open Portable Memory format inside the seal, so it is yours to take elsewhere.",
  ],
  sealed: "Saved, sealed. Keep the passphrase somewhere safe: nothing else opens it.",
  open: "Saved, and not sealed: it holds your sensitive groups too. Keep it where you keep private things.",
  bring: "This copy is sealed.",
} as const;
