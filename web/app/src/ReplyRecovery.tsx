// Under a reply whose run failed (decision 1014, from the owner's board
// "Chat after a failed brief"): Reconnect for each connector whose sign-in
// a step found refused, which opens Settings, Connectors, and Run again,
// which sends the person's message once more. Run again is an icon beside
// Copy; a reply with no words
// has no Copy, and there it is a button with its name. Nothing under any
// other reply. The rules and words are in stepProblems.ts.

import { Link } from "react-router";
import { Icon } from "./Icon";
import { connectorsPath, reconnectLabel, reconnects, reconnectSays, runAgainSays, runAgainText, runFailed, type AskedMessage, type FailedStep } from "./stepProblems";
import { isActive, send, useLive } from "./turns";

type Failed = { chatId: string; steps: FailedStep[]; turnError: boolean; asked: AskedMessage | undefined };

/** Run again: an icon among a reply's actions, or with its name when it stands alone. */
export function RunAgain({ chatId, steps, turnError, asked, named = false }: Failed & { named?: boolean }) {
  const busy = isActive(useLive(chatId));
  const again = runAgainText(asked);
  if (!runFailed(steps, turnError) || again === "") return null;
  return (
    <button type="button" className={named ? "button" : "copy-button"} title={runAgainSays} aria-label="Run again" disabled={busy} onClick={() => send(chatId, again)}>
      <Icon name="retry" size={16} />
      <span className={named ? undefined : "action-label"}>Run again</span>
    </button>
  );
}

export function ReplyRecovery({ hasText, ...failed }: Failed & { hasText: boolean }) {
  if (!runFailed(failed.steps, failed.turnError)) return null;
  const names = reconnects(failed.steps);
  if (names.length === 0 && (hasText || runAgainText(failed.asked) === "")) return null;
  return (
    <div className="reply-recovery">
      {names.map((name) => (
        <Link key={name} className="button button-primary" to={connectorsPath} title={reconnectSays(name)}>
          {reconnectLabel(name)}
        </Link>
      ))}
      {!hasText && <RunAgain {...failed} named />}
    </div>
  );
}
