// Photo size (P9-06): the choices of Settings, Photo size, what each says
// in its dropdown, the line under the dropdown, the quality's dropdown
// (decision 1016), and how the
// turn inspector says the size an image was sent at.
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

/** A choice as its dropdown says it: "Medium, 1,024 px". Original has no size of its own. */
export function optionLabel(c: PhotoChoice): string {
  return c.edge > 0 ? `${c.label}, ${c.edge.toLocaleString("en-US")} px` : `${c.label}, as it was taken`;
}

/** The choice a setting's value is, or null for a value set elsewhere, such as on General. */
export function choiceOf(value: string): PhotoChoice | null {
  const n = Number(value.trim());
  if (!Number.isInteger(n)) return null;
  const edge = n < 0 ? 0 : n;
  return photoChoices.find((c) => c.edge === edge) ?? null;
}

/** The long edge a setting's value asks for: 0, as it is stored, for a value that is no size. */
function edgeOf(value: string): number {
  const n = Number(value.trim());
  return Number.isFinite(n) && n > 0 ? n : 0;
}

/**
 * The quiet line under a dropdown: about what a phone photo costs at the
 * chosen size, then the default when another size is chosen, or where a
 * size that is none of the choices came from. Empty when there is nothing
 * to say: the default is chosen and the install has no estimate.
 */
export function costLine(value: string, perToken: number, defaultValue: string): string {
  const size = phoneSizeAt(edgeOf(value));
  const tokens = tokensFor(size.width, size.height, perToken);
  const parts: string[] = [];
  if (tokens > 0) parts.push(`About ${roughly(tokens)} tokens for a phone photo.`);
  const chosen = choiceOf(value);
  const usual = choiceOf(defaultValue);
  if (chosen === null) parts.push("Typed in Models and thinking. Pick a size here to use one of these instead.");
  else if (usual !== null && usual.edge !== chosen.edge) parts.push(`The default is ${usual.label}.`);
  return parts.join(" ");
}

/** How finely a shrunken photo is written, the JPEG quality from 1 to 100. */
export const qualityKey = "uploads.image_quality";

export type QualityChoice = {
  quality: number;
  label: string;
};

/** The quality dropdown's choices, lowest first. The setting's default, 85, is High. */
export const qualityChoices: readonly QualityChoice[] = [
  { quality: 60, label: "Low" },
  { quality: 75, label: "Medium" },
  { quality: 85, label: "High" },
  { quality: 95, label: "Highest" },
];

/** A quality as its dropdown says it: "High, 85 of 100". */
export function qualityLabel(c: QualityChoice): string {
  return `${c.label}, ${c.quality} of 100`;
}

/** The quality choice a setting's value is, or null for a value set elsewhere. */
export function qualityOf(value: string): QualityChoice | null {
  const n = Number(value.trim());
  if (!Number.isInteger(n)) return null;
  return qualityChoices.find((c) => c.quality === n) ?? null;
}

/**
 * The quiet line under the quality dropdown: what the quality changes, then
 * the default when another is chosen, or where a value that is none of the
 * choices came from.
 */
export function qualityLine(value: string, defaultValue: string): string {
  const parts = ["Higher keeps more detail in more bytes. The tokens stay the same."];
  const chosen = qualityOf(value);
  const usual = qualityOf(defaultValue);
  if (chosen === null) parts.push("Typed in Models and thinking. Pick one here to use one of these instead.");
  else if (usual !== null && usual.quality !== chosen.quality) parts.push(`The default is ${usual.label}.`);
  return parts.join(" ");
}

/** What the screen calls a quality that is none of the choices. */
export function customQualityLabel(value: string): string {
  return `Your own quality, ${value.trim()}`;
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
