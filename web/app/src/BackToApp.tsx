// The page Google sends the phone's browser back to when the phone app
// started the sign-in (decision 1106). It goes on to the app at once; the
// button is there for a browser that does not follow by itself. The code
// leaves this browser's address bar first.

import { useEffect } from "react";
import { Mark } from "./Mark";
import { returnPath } from "./googleClientWords";
import "./signin-page.css";

export function BackToApp({ to }: { to: string }) {
  useEffect(() => {
    window.history.replaceState(null, "", returnPath);
    window.location.assign(to);
  }, [to]);
  return (
    <main className="si-page">
      <div className="si-card">
        <Mark size={28} />
        <h1 className="si-title">Back to Keystone</h1>
        <a className="button button-primary" href={to}>
          Open the app
        </a>
      </div>
    </main>
  );
}
