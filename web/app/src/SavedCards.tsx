// Settings → Browser use → Saved cards (decision 1022): the cards the agent
// may pay with, each by its label and expiry, with Remove, and Add a card.
// The agent pays only after the person approves that one payment in the
// chat, and Keystone types the card itself; the agent never sees it. The
// form's inputs carry the card autocomplete names, so the person's own
// browser or password manager can fill it on their device. Built from the
// tokens as the rows beside it, with no mockup: provisional on the agent
// mockups (P1-05).

import { useEffect, useId, useRef, useState, type FormEvent } from "react";
import { ApiError } from "./api";
import { listCards, removeCard, saveCard, type Card, type NewCard } from "./cardCalls";
import { said } from "./SettingsParts";
import "./signin-cards.css";

export const cardWords = {
  title: "Saved cards",
  about: "Cards the agent can pay with. It always asks you first, showing the site and the total, and Keystone types the card itself: the agent never sees it.",
  none: "No card saved. Without one, the agent stops at checkout and you pay yourself.",
  add: "Add a card",
  remove: "Remove",
  removeAsk: (label: string) => `Remove ${label}? The agent will no longer be able to pay with it.`,
  nickname: "Name in Keystone (optional)",
  number: "Card number",
  month: "Expiry month",
  year: "Expiry year",
  cvc: "Security code",
  name: "Name on card",
  postal: "Billing ZIP or postal code",
  save: "Save card",
  cancel: "Cancel",
  expires: (e: string) => `Expires ${e}`,
};

const empty: NewCard = { nickname: "", number: "", exp_month: "", exp_year: "", cvc: "", name: "", postal: "" };

export function SavedCards({ onSignedOut }: { onSignedOut: () => void }) {
  const id = useId();
  const [cards, setCards] = useState<Card[]>();
  const [adding, setAdding] = useState(false);
  const [form, setForm] = useState<NewCard>(empty);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [note, setNote] = useState("");
  const signedOut = useRef(onSignedOut);
  signedOut.current = onSignedOut;

  useEffect(() => {
    listCards()
      .then(setCards)
      .catch((e) => {
        if (e instanceof ApiError && e.kind === "signed-out") signedOut.current();
        else setError("Your saved cards could not be read.");
      });
  }, []);

  async function run(what: () => Promise<void>, failed: string): Promise<boolean> {
    if (busy) return false;
    setBusy(true);
    setError("");
    setNote("");
    try {
      await what();
      return true;
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
      else setError(said(e, failed));
      return false;
    } finally {
      setBusy(false);
    }
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    const ok = await run(async () => {
      const c = await saveCard(form);
      setCards((list) => [...(list ?? []), c]);
      setNote(`${c.label} is saved.`);
    }, "The card could not be saved.");
    if (ok) {
      setForm(empty);
      setAdding(false);
    }
  }

  const set = (k: keyof NewCard) => (e: { target: { value: string } }) => setForm((f) => ({ ...f, [k]: e.target.value }));
  const field = (k: keyof NewCard, label: string, auto: string, extra: Record<string, string> = {}) => (
    <>
      <label className="sic-label" htmlFor={`${id}-${k}`}>
        {label}
      </label>
      <input id={`${id}-${k}`} className="input sic-input" name={k} autoComplete={auto} value={form[k]} disabled={busy} onChange={set(k)} spellCheck={false} autoCorrect="off" {...extra} />
    </>
  );

  if (!cards && !error) return null;
  return (
    <div className="sg-row saved-cards" data-setting="browser.saved_cards">
      <div className="sg-head">
        <span className="sg-title">
          <span className="sg-open" id={`${id}-name`}>
            {cardWords.title}
          </span>
        </span>
        <span className="sg-line">{cardWords.about}</span>
      </div>
      {cards && (
        <ul className="sis-list" aria-labelledby={`${id}-name`}>
          {cards.length === 0 && <li className="sis-none">{cardWords.none}</li>}
          {cards.map((c) => (
            <li key={c.id} className="sis-site">
              <span className="sis-main">
                <span className="sis-domain">{c.label}</span>
                <span className="sis-line">{cardWords.expires(c.expires)}</span>
              </span>
              <span className="sis-acts">
                <button
                  type="button"
                  className="sg-act sis-forget"
                  disabled={busy}
                  onClick={() => {
                    if (!window.confirm(cardWords.removeAsk(c.label))) return;
                    void run(async () => {
                      setCards(await removeCard(c.id));
                      setNote(`${c.label} is removed.`);
                    }, "The card could not be removed.");
                  }}
                >
                  {cardWords.remove}
                </button>
              </span>
            </li>
          ))}
        </ul>
      )}
      {!adding && (
        <button type="button" className="button sis-button" disabled={busy} onClick={() => setAdding(true)}>
          {cardWords.add}
        </button>
      )}
      {adding && (
        <form className="sic-form sis-password-form" method="post" action="#" onSubmit={(e) => void submit(e)}>
          {field("number", cardWords.number, "cc-number", { inputMode: "numeric" })}
          {field("exp_month", cardWords.month, "cc-exp-month", { inputMode: "numeric", placeholder: "MM" })}
          {field("exp_year", cardWords.year, "cc-exp-year", { inputMode: "numeric", placeholder: "YYYY" })}
          {field("cvc", cardWords.cvc, "cc-csc", { inputMode: "numeric" })}
          {field("name", cardWords.name, "cc-name")}
          {field("postal", cardWords.postal, "postal-code")}
          {field("nickname", cardWords.nickname, "off")}
          <span className="sis-acts">
            <button type="submit" className="button button-primary" disabled={busy}>
              {cardWords.save}
            </button>
            <button
              type="button"
              className="button"
              disabled={busy}
              onClick={() => {
                setAdding(false);
                setForm(empty);
                setError("");
              }}
            >
              {cardWords.cancel}
            </button>
          </span>
        </form>
      )}
      <p className="set-hint sis-note" role="status">
        {note}
      </p>
      {error && (
        <p className="form-error sg-error" role="alert">
          {error}
        </p>
      )}
    </div>
  );
}
