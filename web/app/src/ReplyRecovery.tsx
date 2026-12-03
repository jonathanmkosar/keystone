// Under a reply whose run failed (decision 1014, from the owner's board
// "Chat after a failed brief"): Reconnect for each connector whose sign-in
// a step found refused, which opens Settings, Connectors, and Run again,
// which sends the person's message once more. Nothing under any other
// reply. The rules and words are in stepProblems.ts.

import { Link } from "react-router";
import { Icon } from "./Icon";
import { connectorsPath, reconnectLabel, reconnects, reconnectSays, runAgainSays, runAgainText, runFailed, type AskedMessage, type FailedStep } from "./stepProblems";
import { isActive, send, useLive } from "./turns";

export function ReplyRecovery({ chatId, steps, turnError, asked }: { chatId: string; steps: FailedStep[]; turnError: boolean; asked: AskedMessage | undefined }) {
  const busy = isActive(useLive(chatId));
  if (!runFailed(steps, turnError)) return null;
  const names = reconnects(steps);
  const again = runAgainText(asked);
  if (names.length === 0 && again === "") return null;
  return (
    <div className="reply-recovery">
      {names.map((name) => (
        <Link key={name} className="button button-primary" to={connectorsPath} title={reconnectSays(name)}>
          {reconnectLabel(name)}
        </Link>
      ))}
      {again !== "" && (
        <button type="button" className="button" title={runAgainSays} disabled={busy} onClick={() => send(chatId, again)}>
          <Icon name="retry" size={16} />
          Run again
        </button>
      )}
    </div>
  );
}
