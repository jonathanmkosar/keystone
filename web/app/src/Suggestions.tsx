// The quick buttons under the new chat's composer (P10-21), provisional on
// the owner's look: there is no mockup file for them yet. The server picks
// them by rules over what it keeps, with no model call, and says what each
// does; this draws them and does it. A button that needs the person wears
// the soft copper accent and comes first. None sends a message: one opens a
// screen or a chat, one starts a scheduled run and opens its chat, one puts
// a starter in the composer, one turns Research on.
// docs/architecture/suggestions.md is the whole of it.

import { useEffect, useState } from "react";
import { useNavigate } from "react-router";
import { ApiError, call, runScheduleNow } from "./api";
import { useChats } from "./chats";
import { Icon } from "./Icon";
import { SuggestionsLoading } from "./Loading";
import { armResearch, newChatKey } from "./researchCalls";
import { pathFor, readSuggestions, runPath, runProblem, shownSuggestions, sourceIcon, type Suggestion } from "./suggestionRules";
import { offScreen } from "./views"; // P15-04: none that leads to a view the person does not have
import { useHasView, useViews } from "./viewsCalls";
import "./suggestions.css";

/** The suggestions for the signed-in person. A server without the route, or one that fails, offers none. */
export async function loadSuggestions(): Promise<Suggestion[]> {
  return readSuggestions(await call("GET", "/api/v1/suggestions"));
}

export function Suggestions({
  personId,
  incognito,
  onCompose,
  onProblem,
}: {
  personId: string;
  /** The new chat will be incognito: none are shown. */
  incognito: boolean;
  /** Puts words in the composer for the person to finish, and gives it the focus. Empty words give the focus alone. */
  onCompose: (text: string) => void;
  /** Says why a press did nothing, or clears it with "". */
  onProblem: (text: string) => void;
}) {
  const navigate = useNavigate();
  const { refresh, lost } = useChats();
  const [list, setList] = useState<Suggestion[]>([]);
  const [read, setRead] = useState(false); // the first answer is in, or will not come
  const [running, setRunning] = useState(""); // the label of the run being started

  useEffect(() => {
    let live = true;
    loadSuggestions().then(
      (got) => {
        if (!live) return;
        setList(got);
        setRead(true);
      },
      (e) => {
        // They are a comfort: without them the screen is the greeting and the composer.
        if (!live) return;
        setRead(true);
        if (e instanceof ApiError && e.kind === "signed-out") lost();
      },
    );
    return () => {
      live = false;
    };
  }, [lost]);

  async function press(s: Suggestion) {
    onProblem("");
    const to = pathFor(s.action);
    if (to) {
      navigate(to);
      return;
    }
    switch (s.action.type) {
      case "compose":
        onCompose(s.action.text);
        return;
      case "research":
        armResearch(newChatKey(personId), true);
        onCompose("");
        return;
      case "run_schedule":
        setRunning(s.label);
        try {
          const run = await runScheduleNow(s.action.schedule_id);
          refresh(); // the run's chat joins the side menu
          navigate(runPath(run));
        } catch (e) {
          setRunning("");
          if (e instanceof ApiError && e.kind === "signed-out") lost();
          else onProblem(runProblem(s.label, e instanceof ApiError ? e.kind : "", e instanceof ApiError ? e.code : ""));
        }
        return;
    }
  }

  const views = useViews();
  const schedules = useHasView("scheduled");
  const research = useHasView("tasks");
  const theirs = (s: Suggestion) => {
    if (s.action.type === "run_schedule") return schedules;
    if (s.action.type === "research") return research;
    return !offScreen(views, pathFor(s.action) ?? "");
  };

  // While they are read, their places are kept, so the buttons do not push in (decision 1010).
  if (!read && !incognito) return <SuggestionsLoading />;
  const shown = shownSuggestions(list, incognito).filter(theirs);
  if (shown.length === 0) return null;
  return (
    <ul className="suggestions" aria-label="Suggestions">
      {shown.map((s) => (
        <li key={`${s.kind}:${s.label}`}>
          <button type="button" className={s.kind === "needs_you" ? "suggestion is-needed" : "suggestion"} title={s.says || undefined} disabled={running !== ""} aria-busy={running === s.label || undefined} onClick={() => void press(s)}>
            <Icon name={sourceIcon(s.source)} size={16} />
            <span className="suggestion-label">{running === s.label ? "Starting…" : s.label}</span>
          </button>
        </li>
      ))}
    </ul>
  );
}
