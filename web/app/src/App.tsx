import { useCallback, useEffect, useState } from "react";
import { Navigate, Route, Routes, useMatch } from "react-router";
import { ArtifactPage, Artifacts } from "./ArtifactPage";
import { accessSignIn, ApiError, leavingTo, listSettings, me, setSetting, signOut, type Person } from "./api";
import { AccessPage } from "./AccessPage";
import { accessWords } from "./accessWords";
import { Shell } from "./Shell";
import { NotReady, SignIn } from "./SignIn";
import { ChatPage, Start } from "./Chat";
import { ChatsProvider } from "./chats";
import { Chats, Missing } from "./pages";
import { Agents } from "./Agents"; // P8-13
import { Settings } from "./Settings";
import { Money } from "./Money";
import { Scheduled } from "./Scheduled";
import { SkillsPage } from "./SkillsPage";
import { LoadingFrame } from "./Loading";
import { Memory, MemoryFromChats, MemoryNewPage, MemoryPageScreen } from "./Memory";
import { ProjectPage, Projects } from "./Projects";
import { Operations } from "./Operations";
import { useTheme, type ThemeChoice } from "./theme";
import { CheckPage, DonePage, LeftPage, StatePage, TodayPage } from "./Today";
import { ViewGuard } from "./ViewGuard"; // P15-04: a screen of a view the person does not have says so
import { useViewsOf } from "./viewsCalls";

// The setting that holds a person's theme, so it follows them to another
// browser. The browser's own copy is what the page wears before sign-in.
const themeSetting = "appearance.theme";

type Session =
  | { state: "loading" }
  | { state: "signed-in"; person: Person }
  | { state: "signed-out" }
  | { state: "no-entry"; title: string; line: string; help?: string; signOut: string } // P2-06: Cloudflare Access let them through and Keystone has nobody for them
  | { state: "not-ready"; status: number };

// With no session, the page asks the Access door once before it shows the
// sign-in card (P2-06). A person Cloudflare Access let through is signed in
// with no card; a verified email that is nobody's, and a disabled person,
// get the plain page; everything else is the card, as ever.
async function throughAccess(): Promise<Session> {
  const got = await accessSignIn();
  switch (got.state) {
    case "signed-in":
      return { state: "signed-in", person: got.person };
    case "no-account":
      return { state: "no-entry", title: accessWords.noAccountTitle, line: accessWords.noAccount(got.email), help: accessWords.noAccountHelp, signOut: got.signOut };
    case "disabled":
      return { state: "no-entry", title: accessWords.disabledTitle, line: got.said, signOut: "" };
    default:
      return { state: "signed-out" };
  }
}

export function App() {
  const [session, setSession] = useState<Session>({ state: "loading" });
  const [theme, setTheme] = useTheme();
  const alone = useMatch("/artifacts/:id") !== null; // an artifact's publish link (P9-03)

  const check = useCallback(async () => {
    setSession({ state: "loading" });
    try {
      setSession({ state: "signed-in", person: await me() });
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") setSession(await throughAccess());
      else setSession({ state: "not-ready", status: e instanceof ApiError ? e.status : 0 });
    }
  }, []);

  useEffect(() => {
    void check();
  }, [check]);

  const leave = useCallback(async () => {
    try {
      await signOut();
    } catch {
      // Whatever the server said, ask it again who is signed in.
    }
    // A person who came through Cloudflare Access leaves that too (P2-06):
    // otherwise the next check would sign them straight back in.
    const next = leavingTo();
    if (next) {
      window.location.assign(next);
      return;
    }
    await check();
  }, [check]);

  // At sign-in, a theme the person chose on any browser replaces this
  // browser's. A person who never chose one keeps what this browser has.
  const signedIn = session.state === "signed-in";
  useViewsOf(signedIn); // P15-04: the menus and screens the person has
  useEffect(() => {
    if (!signedIn) return;
    let live = true;
    listSettings().then(
      ({ settings }) => {
        const kept = settings.find((s) => s.key === themeSetting);
        if (live && kept?.overridden && (kept.value === "dark" || kept.value === "light" || kept.value === "system")) setTheme(kept.value);
      },
      () => {
        // The theme is a comfort. The browser's own choice stands.
      },
    );
    return () => {
      live = false;
    };
  }, [signedIn, setTheme]);

  // A choice made while signed in is worn at once and kept with the settings.
  const chooseTheme = useCallback(
    (choice: ThemeChoice) => {
      setTheme(choice);
      setSetting(themeSetting, choice).catch(() => {
        // Still worn here, and kept in this browser.
      });
    },
    [setTheme],
  );

  if (session.state === "loading") {
    // The frame the person is about to use, with bars where its words will be (decision 1010).
    return <LoadingFrame />;
  }

  if (session.state === "not-ready") {
    return <NotReady status={session.status} theme={theme} onTheme={setTheme} onRetry={check} />;
  }

  if (session.state === "no-entry") {
    return <AccessPage title={session.title} line={session.line} help={session.help} signOut={session.signOut} theme={theme} onTheme={setTheme} onRetry={check} />;
  }

  if (session.state === "signed-out") {
    return (
      <SignIn
        theme={theme}
        onTheme={setTheme}
        onSignedIn={(person) => setSession({ state: "signed-in", person })}
        onNotReady={(status) => setSession({ state: "not-ready", status })}
      />
    );
  }

  // An artifact's publish link shows it alone, outside the frame (P9-03).
  if (alone) return <ViewGuard><ArtifactPage /></ViewGuard>;

  return (
    <ChatsProvider onSignedOut={check}>
      <Shell person={session.person} onSignOut={leave}>
        <ViewGuard>
        <Routes>
          <Route path="/" element={<Start person={session.person} />} />
          <Route path="/signin" element={<Navigate to="/" replace />} />
          <Route path="/search" element={<Navigate to="/chats" replace state={{ find: true }} />} />
          <Route path="/chats" element={<Chats />} />
          <Route path="/chats/:id" element={<ChatPage person={session.person} />} />
          <Route path="/projects" element={<Projects />} />
          <Route path="/projects/:id" element={<ProjectPage person={session.person} />} />
          <Route path="/artifacts" element={<Artifacts />} />
          <Route path="/agents" element={<Agents onSignedOut={check} />} />
          <Route path="/scheduled" element={<Scheduled />} />
          <Route path="/brief" element={<TodayPage onSignedOut={check} />} />
          <Route path="/brief/list" element={<StatePage onSignedOut={check} />} />
          <Route path="/brief/done" element={<DonePage onSignedOut={check} />} />
          <Route path="/brief/check" element={<CheckPage onSignedOut={check} />} />
          <Route path="/brief/left" element={<LeftPage onSignedOut={check} />} />
          <Route path="/money" element={<Money onSignedOut={check} />} />
          <Route path="/skills" element={<SkillsPage tab="skills" onSignedOut={check} />} />
          <Route path="/skills/hooks" element={<SkillsPage tab="hooks" onSignedOut={check} />} />
          <Route path="/skills/fixes" element={<SkillsPage tab="fixes" onSignedOut={check} />} />
          <Route path="/memory" element={<Memory />} />
          <Route path="/memory/new" element={<MemoryNewPage />} />
          <Route path="/memory/pages/:id" element={<MemoryPageScreen />} />
          <Route path="/memory/from-chats/:space" element={<MemoryFromChats />} />
          <Route path="/operations" element={<Operations onSignedOut={check} />} />
          <Route
            path="/settings/*"
            element={<Settings person={session.person} theme={theme} onTheme={chooseTheme} onSignedOut={check} onSignOut={leave} />}
          />
          <Route path="*" element={<Missing />} />
        </Routes>
        </ViewGuard>
      </Shell>
    </ChatsProvider>
  );
}
