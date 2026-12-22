// What a person does with a background task or a scheduled run once it has
// ended (decision 1090), in the task's own chat: run it again in a new chat,
// change its words first, make it a scheduled task, or delete it with its
// chat. A scheduled run is run, changed and deleted through its schedule.
import { useState, type FormEvent } from "react";
import { Link, useNavigate } from "react-router";
import { ApiError, deleteTask, runScheduleNow, runTaskAgain, type Task } from "./api";
import { useChats } from "./chats";
import { Icon } from "./Icon";
import { ModelSelect } from "./ModelSelect";
import { said } from "./SettingsParts";

export function TaskActions({ chatId, task }: { chatId: string; task: Task }) {
  const go = useNavigate();
  const { refresh } = useChats();
  const [mode, setMode] = useState<"" | "edit" | "delete">("");
  const [text, setText] = useState(task.task);
  const [model, setModel] = useState(task.model ?? "");
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const run = task.chat_id === task.work_chat_id; // a scheduled run works in the chat it was started in

  async function act(what: () => Promise<string>, fallback: string) {
    setBusy(true);
    setProblem("");
    try {
      const to = await what();
      refresh();
      setBusy(false);
      setMode("");
      go(to);
    } catch (e) {
      setBusy(false);
      setProblem(e instanceof ApiError && e.kind === "signed-out" ? "You are signed out. Sign in, then try again." : said(e, fallback));
    }
  }

  const again = (words?: string, on?: string) =>
    act(async () => {
      if (task.schedule_id) {
        const started = await runScheduleNow(task.schedule_id);
        return started.chat_id ? `/chats/${started.chat_id}` : `/scheduled?s=${encodeURIComponent(task.schedule_id)}`;
      }
      return `/chats/${(await runTaskAgain(chatId, task.id, words, on)).work_chat_id}`;
    }, "It did not start. Try again.");

  if (mode === "edit") {
    return (
      <form
        className="task-edit"
        onSubmit={(e: FormEvent) => {
          e.preventDefault();
          void again(text.trim(), model);
        }}
      >
        <textarea className="textarea textarea-tall" aria-label="What to do" value={text} disabled={busy} onChange={(e) => setText(e.target.value)} />
        <ModelSelect value={model} onChange={setModel} disabled={busy} />
        {problem && (
          <p className="task-problem" role="alert">
            {problem}
          </p>
        )}
        <div className="task-actions">
          <button type="submit" className="button button-primary" disabled={busy || text.trim() === ""}>
            Run it in a new chat
          </button>
          <button type="button" className="button" disabled={busy} onClick={() => setMode("")}>
            Cancel
          </button>
        </div>
      </form>
    );
  }
  return (
    <>
      <div className="task-actions">
        {mode === "delete" ? (
          <>
            <button type="button" className="button button-danger" disabled={busy} onClick={() => void act(async () => (await deleteTask(chatId, task.id), "/"), "It was not deleted. Try again.")}>
              Delete it and this chat
            </button>
            <button type="button" className="button" disabled={busy} onClick={() => setMode("")}>
              Keep
            </button>
          </>
        ) : (
          <>
            {(!run || task.schedule_id) && (
              <button type="button" className="button" disabled={busy} onClick={() => void again()}>
                <Icon name="retry" size={16} />
                Run again
              </button>
            )}
            {task.schedule_id ? (
              <Link className="button" to={`/scheduled?s=${encodeURIComponent(task.schedule_id)}`}>
                <Icon name="scheduled" size={16} />
                Manage schedule
              </Link>
            ) : (
              <>
                {!run && (
                  <button type="button" className="button" onClick={() => setMode("edit")}>
                    <Icon name="pencil" size={16} />
                    Edit
                  </button>
                )}
                <Link className="button" to="/scheduled?new" state={{ name: task.title, prompt: task.task, model: task.model }}>
                  <Icon name="scheduled" size={16} />
                  Make it scheduled
                </Link>
              </>
            )}
            <button type="button" className="button" onClick={() => setMode("delete")}>
              <Icon name="trash" size={16} />
              Delete
            </button>
          </>
        )}
      </div>
      {problem && (
        <p className="task-problem" role="alert">
          {problem}
        </p>
      )}
    </>
  );
}
