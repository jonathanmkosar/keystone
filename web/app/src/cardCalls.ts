// Saved cards (decision 1022): the routes Settings → Browser use → Saved
// cards calls. A card's number and security code go to Keystone's own
// route once, when saved, and no route gives them back.

import { ApiError, call } from "./api";

export type Card = {
  id: string;
  nickname?: string;
  brand: string;
  last4: string;
  expires: string;
  label: string;
  added: string;
};

export type NewCard = {
  nickname: string;
  number: string;
  exp_month: string;
  exp_year: string;
  cvc: string;
  name: string;
  postal: string;
};

const cards = "/api/v1/browser/cards";

function list(v: unknown): Card[] {
  if (typeof v !== "object" || v === null || !Array.isArray((v as { cards?: unknown }).cards)) throw new ApiError("not-ready", 200);
  return (v as { cards: Card[] }).cards;
}

export async function listCards(): Promise<Card[]> {
  return list(await call("GET", cards));
}

export async function saveCard(c: NewCard): Promise<Card> {
  const d = await call("POST", cards, c);
  if (typeof d !== "object" || d === null) throw new ApiError("not-ready", 200);
  return d as Card;
}

export async function removeCard(id: string): Promise<Card[]> {
  return list(await call("DELETE", `${cards}/${encodeURIComponent(id)}`));
}
