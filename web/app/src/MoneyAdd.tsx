// Adding to the Money page (P30): a SimpleFIN setup token, or a CSV file,
// which is looked at first and kept on a press.

import { useState, type FormEvent } from "react";
import { ApiError } from "./api";
import { Info } from "./Info";
import { said } from "./Money";
import { connectFeed, sendMoneyFile, type Account, type AccountKind, type FileRead } from "./moneyCalls";
import { dollars, kindWords, kinds } from "./moneyWords";

const fileWords = { statement: "A statement", venmo: "A Venmo statement", payroll: "A payroll report" };

export function AddMoney({ accounts, onDone, onSignedOut }: { accounts: Account[]; onDone: () => void; onSignedOut: () => void }) {
  const [token, setToken] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [file, setFile] = useState<File>();
  const [read, setRead] = useState<FileRead>();
  const [flip, setFlip] = useState(false);
  const [into, setInto] = useState(""); // an account's id, or "" for a new one
  const [name, setName] = useState("");
  const [kind, setKind] = useState<AccountKind>("card");

  async function run(what: () => Promise<void>, fallback: string) {
    setBusy(true);
    setError("");
    try {
      await what();
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
      else setError(said(e, fallback));
    } finally {
      setBusy(false);
    }
  }

  function connect(e: FormEvent) {
    e.preventDefault();
    void run(async () => {
      await connectFeed(token.trim());
      setToken("");
      onDone();
    }, "SimpleFIN could not be connected.");
  }

  function look(f: File, turned: boolean) {
    void run(async () => {
      const got = await sendMoneyFile(f, { flip: turned, look: true });
      setFile(f);
      setFlip(turned);
      if (!read || f !== file) {
        const theirs = got.kind === "venmo" ? accounts.find((a) => a.kind === "wallet") : accounts[0];
        setInto(theirs?.id ?? "");
        setName(got.kind === "venmo" ? "Venmo" : "");
        setKind(got.kind === "venmo" ? "wallet" : "card");
      }
      setRead(got);
    }, "The file could not be read.");
  }

  function keep(e: FormEvent) {
    e.preventDefault();
    if (!file || !read) return;
    void run(async () => {
      const where = read.kind === "payroll" ? {} : into ? { account: into } : { newAccount: name.trim(), kind };
      await sendMoneyFile(file, { flip, ...where });
      setFile(undefined);
      setRead(undefined);
      onDone();
    }, "The file could not be added.");
  }

  const ready = read !== undefined && read.rows > 0 && (read.kind === "payroll" || into !== "" || name.trim() !== "");
  return (
    <section className="money-add">
      <form onSubmit={connect}>
        <h2 className="sched-label">Connect your accounts</h2>
        <div className="sched-card money-add-card">
          <p className="money-add-line">
            Paste a SimpleFIN setup token.{" "}
            <Info
              title="SimpleFIN"
              points={[
                "SimpleFIN is a paid service that signs in to your banks for you and lets Keystone read them. Keystone never has your bank's password.",
                <>
                  Make an account at{" "}
                  <a href="https://bridge.simplefin.org" target="_blank" rel="noreferrer">
                    bridge.simplefin.org
                  </a>
                  , connect your banks there, then make a setup token for a new app.
                </>,
                "A setup token works once. The address it gives is kept encrypted and can only read.",
              ]}
            />
          </p>
          <div className="money-inline">
            <input className="input money-wide" type="password" autoComplete="off" aria-label="Setup token" placeholder="Setup token" value={token} onChange={(e) => setToken(e.target.value)} />
            <button type="submit" className="button button-primary" disabled={busy || token.trim() === ""}>
              Connect
            </button>
          </div>
        </div>
      </form>
      <form onSubmit={keep}>
        <h2 className="sched-label">Or add a file</h2>
        <div className="sched-card money-add-card">
          <p className="money-add-line">
            A CSV from your bank, Venmo or payroll.{" "}
            <Info
              title="Files"
              points={["Download your statement as CSV from the bank, the card or Venmo, or a payroll report.", "You see what is in it before it is added.", "Adding the same file twice adds nothing twice, and any file can be taken back."]}
            />
          </p>
          <input
            type="file"
            accept=".csv,text/csv"
            aria-label="CSV file"
            disabled={busy}
            onChange={(e) => {
              const f = e.target.files?.[0];
              if (f) look(f, false);
            }}
          />
          {read && file && (
            <>
              <p className="money-add-line">
                {fileWords[read.kind]}, {read.rows === 1 ? "1 line" : `${read.rows} lines`}
                {read.left > 0 ? `, ${read.left} left out` : ""}
                {read.kind === "payroll" ? "." : `: ${dollars(read.out_cents)} out and ${dollars(read.in_cents)} in.`}
              </p>
              <table className="money-look">
                <tbody>
                  {read.first.map((l, i) => (
                    <tr key={i}>
                      <td>{l.day}</td>
                      <td>{l.payee}</td>
                      <td className="money-num">{dollars(l.cents)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
              {read.kind === "statement" && (
                <label className="money-check">
                  <input type="checkbox" checked={flip} disabled={busy} onChange={(e) => look(file, e.target.checked)} /> Purchases should be below zero: turn the amounts round
                </label>
              )}
              {read.kind !== "payroll" && (
                <div className="money-inline">
                  <label className="field">
                    <span className="field-label">Account</span>
                    <select className="input" value={into} onChange={(e) => setInto(e.target.value)}>
                      {accounts.map((a) => (
                        <option key={a.id} value={a.id}>
                          {a.name}
                        </option>
                      ))}
                      <option value="">A new one</option>
                    </select>
                  </label>
                  {into === "" && (
                    <>
                      <label className="field">
                        <span className="field-label">Its name</span>
                        <input className="input" value={name} onChange={(e) => setName(e.target.value)} />
                      </label>
                      <label className="field">
                        <span className="field-label">Kind</span>
                        <select className="input" value={kind} onChange={(e) => setKind(e.target.value as AccountKind)}>
                          {kinds.map((k) => (
                            <option key={k} value={k}>
                              {kindWords[k]}
                            </option>
                          ))}
                        </select>
                      </label>
                    </>
                  )}
                </div>
              )}
              <button type="submit" className="button button-primary money-more" disabled={busy || !ready}>
                Add it
              </button>
            </>
          )}
        </div>
      </form>
      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
    </section>
  );
}
