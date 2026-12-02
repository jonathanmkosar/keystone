// The plain page a person meets when Cloudflare Access let them through and
// Keystone has nobody for them (P2-06): their email has no account here, or
// their account is disabled. It shows no list of people and no password
// box. docs/architecture/access.md says why.

import { accessWords } from "./accessWords";
import { Icon } from "./Icon";
import { Mark } from "./Mark";
import { ThemeSwitch } from "./ThemeSwitch";
import type { ThemeChoice } from "./theme";

export function AccessPage({
  title,
  line,
  help,
  signOut,
  theme,
  onTheme,
  onRetry,
}: {
  title: string;
  line: string;
  help?: string;
  /** The path that ends Cloudflare's session, so the person can come back with another email. Empty shows no link. */
  signOut: string;
  theme: ThemeChoice;
  onTheme: (c: ThemeChoice) => void;
  onRetry: () => void;
}) {
  return (
    <div className="center-page">
      <div className="center-card">
        <div className="brand brand-center">
          <Mark size={40} />
          <span className="wordmark wordmark-large">Keystone</span>
        </div>
        <h1 className="card-title">{title}</h1>
        <p role="status">{line}</p>
        {help ? <p className="quiet">{help}</p> : null}
        {signOut ? (
          <a className="button button-primary" href={signOut}>
            {accessWords.another}
          </a>
        ) : null}
        <button type="button" className="button" onClick={onRetry}>
          <Icon name="retry" size={16} />
          {accessWords.retry}
        </button>
        <ThemeSwitch choice={theme} onChoose={onTheme} />
      </div>
    </div>
  );
}
