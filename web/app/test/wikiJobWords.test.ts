// The proof of what the wiki upkeep fold works out for itself (P8-06, drawn
// to the owner's canvas board ScheduledStates, decision 1013): the folded
// row's counts, the sentence beside Connect Waymarks, each job's place in
// its row, the facts behind Details, and that the one-step setup (P8-11,
// decision 1009) is called as it was built. Invented names only.

import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { connectWords, foldWords, jobFacts, jobState, needsSetup, written, type WikiJob } from "../src/wikiJobWords.ts";

function waymarks(name: string, title: string, over: Partial<WikiJob> = {}): WikiJob {
  const secret = `knowledge.waymarks.${name}`;
  return {
    name,
    title,
    store: "waymarks",
    secret,
    principal: `keystone-${name}`,
    grant: "*:read,search,write_pages",
    on: false,
    problem: `its token, the secret ${secret}, is not in your vault`,
    when: "daily 02:00",
    says: "Every day at 02:00",
    model: "harbour-local",
    budget_usd: 0.25,
    has_token: false,
    held: false,
    ...over,
  };
}

const builtin: WikiJob = {
  name: "builtin_compile",
  title: "Compile pages in the built-in store",
  store: "builtin",
  on: true,
  when: "daily 02:00",
  says: "Every day at 02:00",
  model: "harbour-local",
  budget_usd: 0.1,
  has_token: false,
  held: false,
};

// The board's five: four Waymarks jobs with no token of their own, and the built-in one, on.
const five: WikiJob[] = [waymarks("compile", "Compile pages"), waymarks("lint", "Lint"), waymarks("upkeep", "The daily round"), waymarks("fix_issues", "Fix issues"), builtin];

test("the folded row counts the jobs and the ones that cannot run", () => {
  assert.deepEqual(foldWords(five), { jobs: "5 jobs that keep your wiki tidy", state: "4 jobs cannot run", bad: true });
  assert.deepEqual(foldWords([waymarks("lint", "Lint")]), { jobs: "1 job that keeps your wiki tidy", state: "1 job cannot run", bad: true });
});

test("with every job able to run, the row says how many are on, quietly", () => {
  const ready = five.map((j) => ({ ...j, problem: undefined, has_token: j.store === "waymarks" }));
  assert.deepEqual(foldWords(ready), { jobs: "5 jobs that keep your wiki tidy", state: "1 on", bad: false });
  assert.equal(foldWords(ready.map((j) => ({ ...j, on: true }))).state, "All on");
  assert.equal(foldWords(ready.map((j) => ({ ...j, on: false }))).state, "All off");
  assert.equal(foldWords([]).state, "All off");
});

test("the sentence beside Connect Waymarks counts the jobs that wait on a token", () => {
  assert.equal(five.filter(needsSetup).length, 4);
  assert.equal(connectWords(4, 5), "Four of these jobs work on your wiki in Waymarks, and Keystone is not connected to it for upkeep yet.");
  assert.equal(connectWords(1, 5), "One of these jobs works on your wiki in Waymarks, and Keystone is not connected to it for upkeep yet.");
  assert.equal(connectWords(5, 5), "These jobs work on your wiki in Waymarks, and Keystone is not connected to it for upkeep yet.");
  assert.equal(connectWords(1, 1), "This job works on your wiki in Waymarks, and Keystone is not connected to it for upkeep yet.");
  assert.match(connectWords(13, 20), /^13 of these jobs work /);
  assert.equal(connectWords(0, 5), "", "nothing to connect");
});

test("a job waits on the setup only when its own token is what is missing", () => {
  assert.equal(needsSetup(five[0]), true);
  assert.equal(needsSetup(builtin), false);
  assert.equal(needsSetup(waymarks("lint", "Lint", { has_token: true, problem: undefined })), false);
  assert.equal(needsSetup(waymarks("lint", "Lint", { problem: "your knowledge store is not Waymarks" })), false, "the setup cannot mend another problem");
});

test("the third place of a row is why the job cannot run, or its switch", () => {
  assert.deepEqual(jobState(five[0]), { kind: "cannot", says: "Needs a Waymarks connection" });
  assert.deepEqual(jobState(waymarks("lint", "Lint", { on: true })), { kind: "cannot", says: "Needs a Waymarks connection" }, "on, and still waiting on its token");
  assert.deepEqual(jobState({ ...builtin, problem: "it has no model" }), { kind: "cannot", says: "Cannot run" });
  assert.deepEqual(jobState(builtin), { kind: "switch", says: "On" });
  assert.deepEqual(jobState({ ...builtin, held: true }), { kind: "switch", says: "On, held" });
  assert.deepEqual(jobState({ ...builtin, on: false, held: true }), { kind: "switch", says: "Off" });
});

test("Details keeps every fact the cards showed", () => {
  assert.deepEqual(jobFacts(five[0]), [
    ["Store", "Waymarks"],
    ["Appears in Waymarks as", "keystone-compile"],
    ["Model", "harbour-local"],
    ["Budget", "$0.25 a run"],
    ["Its grant", "*:read,search,write_pages"],
    ["Its token will be kept as", "knowledge.waymarks.compile"],
  ]);
  assert.deepEqual(jobFacts(waymarks("lint", "Lint", { has_token: true, problem: undefined })).at(-1), ["Its token is kept as", "knowledge.waymarks.lint"]);
  assert.deepEqual(jobFacts({ ...builtin, model: undefined }), [
    ["Store", "The built-in store"],
    ["Model", "None chosen"],
    ["Budget", "$0.10 a run"],
  ]);
});

test("what a job's last run wrote, in a sentence", () => {
  const wrote = (state: string, what: string[]) => written({ ...builtin, last_written: { run_id: "r1", state, summary: "", at: "2026-12-03T02:01:00Z", written: what.map((w, i) => ({ what: w, id: `p${i}`, detail: "" })) } });
  assert.equal(wrote("applied", ["page", "page", "raise"]), "Its last run wrote 2 pages and 1 issue change.");
  assert.equal(wrote("applied", []), "Its last run changed nothing.");
  assert.equal(wrote("refused", []), "Its last run's answer asked for more than its grant, so nothing was written.");
  assert.equal(written(builtin), "");
});

test("the fold is closed until it is opened, and the setup is called as it was built", () => {
  const screen = readFileSync(new URL("../src/WikiJobs.tsx", import.meta.url), "utf8");
  // Closed unless the home screen's notice asked for the setup (decision 1018).
  assert.match(screen, /const asked = params\.get\("wiki"\) === "connect";\s+const \[shown, setShown\] = useState\(asked\)/, "closed by default");
  assert.match(screen, /className="wiki-fold-button" aria-expanded=\{shown\}/);
  assert.match(screen, /const base = "\/api\/v1\/wiki-jobs";/);
  assert.match(screen, /call\("POST", `\$\{base\}\/setup`, \{ admin_token: sent\.trim\(\) \}\)/, "the same route, with the same body");
  assert.match(screen, /const sent = token;\s+setToken\(""\);/, "the token is cleared from the page before the call is made");
  assert.match(screen, /type="password" autoComplete="off"/);
  assert.match(screen, /onClick=\{\(\) => setConnecting\(true\)\}>\s+\{refused\.length > 0 \? "Connect Waymarks again" : "Connect Waymarks"\}/, "Connect Waymarks shows the token box");
  assert.match(screen, /\$\{base\}\/\$\{j\.name\}\/\$\{path\}/, "the switch and Run now call what they did");
});

test("the fold's styles are drawn from the tokens, and a row is three places and Details", () => {
  const css = readFileSync(new URL("../src/wiki-jobs.css", import.meta.url), "utf8");
  assert.doesNotMatch(css.replace(/\/\*[\s\S]*?\*\//g, ""), /#[0-9a-fA-F]{3,8}\b|rgb\(|hsl\(/, "no colour is written out");
  assert.match(css, /\.wiki-job-row \{[^}]*grid-template-columns: minmax\(0, 1\.4fr\) minmax\(0, 1fr\) minmax\(0, 1\.2fr\) auto/);
  assert.match(css, /\.wiki-fold-state\.is-bad,\s*\.wiki-job-cannot \{[^}]*color: var\(--err\)/);
  assert.match(css, /\.wiki-job-details\[hidden\] \{[^}]*display: none/, "closed Details are not drawn");
  assert.match(css, /@media \(max-width: 760px\)/);
});

// Search by meaning (decision 1017): Connect Waymarks is offered for it
// when every job has its token, there is a model, and no token is kept.
test("Connect Waymarks is offered for search by meaning alone", async () => {
  const { searchWaits, searchWords } = await import("../src/wikiJobWords.ts");
  assert.equal(searchWaits(undefined), false);
  assert.equal(searchWaits({ connected: false }), false);
  assert.equal(searchWaits({ connected: true, model: "harbour-embed" }), false);
  assert.equal(searchWaits({ connected: false, model: "harbour-embed" }), true);

  assert.equal(connectWords(0, 5), "");
  assert.match(connectWords(0, 5, true), /by what they mean/);
  // A job that waits keeps its own sentence.
  assert.equal(connectWords(2, 5, true), connectWords(2, 5));

  assert.equal(searchWords(undefined), "");
  assert.equal(searchWords({ connected: true, model: "harbour-embed" }), "Search by meaning is connected, with harbour-embed.");
  assert.match(searchWords({ connected: false, model: "harbour-embed" }), /not connected yet.*harbour-embed/);
  assert.match(searchWords({ connected: false }), /waits for an embedding model/);
});
