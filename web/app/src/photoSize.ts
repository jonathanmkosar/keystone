// Photo size (P9-06): the choices of Settings, Photo size, what each says,
// and how the turn inspector says the size an image was sent at.
// PhotoSettings.tsx and Attachments.tsx draw them;
// docs/architecture/uploads.md describes them.
//
// This file imports nothing, so Node's own test runner runs it as it is
// (decision 0501): web/app/test/photoSize.test.ts.

/** The person's long edge for local models, and for hosted and trusted ones. */
export const localEdgeKey = "uploads.image_max_edge_local";
export const cloudEdgeKey = "uploads.image_max_edge_hosted";
/** The install's estimates of how many pixels each counts as one token. */
export const localPerTokenKey = "uploads.image_pixels_per_token_local";
export const cloudPerTokenKey = "uploads.image_pixels_per_token_hosted";

export type PhotoChoice = {
  /** The long edge in pixels; 0 sends a photo as it is stored. */
  edge: number;
  label: string;
};

/** The choices, smallest first. Original is last. */
export const photoChoices: readonly PhotoChoice[] = [
  { edge: 768, label: "Small" },
  { edge: 1024, label: "Medium" },
  { edge: 1568, label: "Large" },
  { edge: 2576, label: "High detail" },
  { edge: 0, label: "Original" },
];

/** A full photo from a phone camera, the size the estimates are for. */
export const phonePhoto = { width: 4032, height: 3024 } as const;

/**
 * The size a phone photo is sent at under a long edge: never larger than
 * it is, and as it is at 0.
 */
export function phoneSizeAt(edge: number): { width: number; height: number } {
  const long = Math.max(phonePhoto.width, phonePhoto.height);
  if (edge <= 0 || edge >= long) return { ...phonePhoto };
  return {
    width: Math.max(1, Math.round((phonePhoto.width * edge) / long)),
    height: Math.max(1, Math.round((phonePhoto.height * edge) / long)),
  };
}

/** About how many tokens w by h pixels cost at perToken pixels a token; 0 when not known. */
export function tokensFor(width: number, height: number, perToken: number): number {
  if (!(width > 0 && height > 0 && perToken > 0)) return 0;
  return Math.ceil((width * height) / perToken);
}

/** A number of tokens for a person: rounded to two figures past a hundred, so it reads as the estimate it is. */
export function roughly(tokens: number): string {
  if (tokens < 100) return String(tokens);
  const step = 10 ** (Math.floor(Math.log10(tokens)) - 1);
  return (Math.round(tokens / step) * step).toLocaleString("en-US");
}

/** The line under a choice: its size and about what a phone photo costs there. */
export function choiceLine(edge: number, perToken: number): string {
  const size = phoneSizeAt(edge);
  const px = edge > 0 ? `${edge.toLocaleString("en-US")} px on the long side` : "As it was taken";
  const tokens = tokensFor(size.width, size.height, perToken);
  return tokens > 0 ? `${px} · about ${roughly(tokens)} tokens a photo` : px;
}

/** The choice a setting's value is, or null for a value set elsewhere, such as on General. */
export function choiceOf(value: string): PhotoChoice | null {
  const n = Number(value.trim());
  if (!Number.isInteger(n)) return null;
  const edge = n < 0 ? 0 : n;
  return photoChoices.find((c) => c.edge === edge) ?? null;
}

/** What the screen calls a value that is none of the choices. */
export function customLabel(value: string): string {
  const n = Number(value.trim());
  return Number.isInteger(n) && n > 0 ? `Your own size, ${n.toLocaleString("en-US")} px` : `Your own size, ${value.trim()}`;
}

/** Reads a number setting's value, and 0 when it is not one. */
export function numberOf(value: string | undefined): number {
  const n = Number((value ?? "").trim());
  return Number.isFinite(n) && n > 0 ? n : 0;
}

/** One image of a call's record, as the turn inspector returns it. */
export type SentImage = {
  width?: number;
  height?: number;
  from_width?: number;
  from_height?: number;
  tokens?: number;
  kept?: string;
  unread?: string;
};

/**
 * What the inspector says of an image that was sent: the size it went at,
 * the size it is stored at when that differs, and about how many tokens.
 */
export function sentImageWords(it: SentImage): string {
  const w = it.width ?? 0;
  const h = it.height ?? 0;
  if (it.kept === "unreadable") return `sent as stored: it could not be read to shrink it${it.unread ? ` (${it.unread})` : ""}`;
  if (w <= 0 || h <= 0) return "sent as an image";
  const at = `${w} × ${h}`;
  const fw = it.from_width ?? 0;
  const fh = it.from_height ?? 0;
  let how = `sent at ${at}`;
  if (it.kept === "original") how = `sent as stored, ${at}`;
  else if (it.kept === "small") how = `sent as stored, ${at}, within the size`;
  else if (fw > 0 && fh > 0 && (fw !== w || fh !== h)) how = `sent at ${at}, shrunk from ${fw} × ${fh}`;
  // Written again at its own size: only to turn it upright.
  else if (fw === w && fh === h) how = `sent at ${at}, turned upright`;
  return it.tokens && it.tokens > 0 ? `${how}, about ${roughly(it.tokens)} tokens` : how;
}
