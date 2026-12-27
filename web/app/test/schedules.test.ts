// The proof of what the Scheduled screen works out for itself (P8-03, drawn
// to the owner's canvas boards, decision 1013): how a time reads, the strip
// under a task's head when its latest run failed and when it offers
// Reconnect Google, how often in a few words, the words and
// the time of the pause toast, and the styles being drawn from the tokens.
// Invented names only.

import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import type { ScheduleRun } from "../src/api.ts";
import { durationMs } from "../src/location.ts";
import {
  capital,
  dayOf,
  failedBanners,
  failedStrip,
  googleReconnect,
  lastSaid,
  nextSays,
  ordinal,
  pausedOne,
  pausedWords,
  pill,
  plainTimes,
  repeats,
  runLine,
  runTime,
  timeOf,
  toastStays,
  when,
  whenAt,
  why,
} from "../src/schedules.ts";
import { readSuggestions } from "../src/suggestionRules.ts";

// Thursday, December 3, 2026, at noon in a zone with no offset.
const now = Date.parse("2026-12-03T12:00:00Z");

function run(over: Partial<ScheduleRun>): ScheduleRun {
  return {
    id: "r1",
    schedule_id: "s1",
    trigger: "schedule",
    due: "2026-12-03T07:00:00Z",
    started: "2026-12-03T07:00:02Z",
    late: false,
    missed: 0,
    status: "done",
    waiting: false,
    steps: 4,
    spent_micros: 10000,
    ...over,
  };
}

test("a time reads with no leading zero and the whole weekday", () => {
  assert.equal(when("2026-12-03T07:00:00Z", now), "today 7:00");
  assert.equal(when("2026-12-04T07:00:00Z", now), "tomorrow 7:00");
  assert.equal(when("2026-12-02T18:30:00Z", now), "yesterday 18:30");
  assert.equal(when("2026-12-01T07:00:00Z", now), "Tuesday 7:00");
  assert.equal(when("2026-12-09T07:00:00Z", now), "Wednesday 7:00");
  assert.equal(when("2026-12-03T00:05:00Z", now), "today 0:05", "the 24-hour clock is kept");
  assert.equal(when(undefined, now), "");
  assert.equal(when("soon", now), "soon", "what is not a time is shown as it came");
});

test("a weekday alone names a day within six days, and past that it has its date", () => {
  assert.equal(when("2026-11-27T07:00:00Z", now), "Friday 7:00");
  assert.equal(when("2026-11-26T07:00:00Z", now), "Thursday 26 Nov 7:00", "a week back is not this Thursday");
  assert.equal(when("2026-12-10T07:00:00Z", now), "Thursday 10 Dec 7:00");
  assert.equal(when("2025-12-01T07:00:00Z", now), "Monday 1 Dec 2025 7:00");
  assert.equal(dayOf("2026-12-01T07:00:00Z", now), "Tuesday");
  assert.equal(dayOf(undefined, now), "");
});

test("a time is read in the zone it was written in, not the browser's", () => {
  // 23:45 on December 3 in a zone six hours behind.
  const late = Date.parse("2026-12-04T05:45:00Z");
  assert.equal(when("2026-12-03T23:30:00-06:00", late), "today 23:30");
  assert.equal(when("2026-12-04T07:00:00-06:00", late), "tomorrow 7:00");
  assert.equal(timeOf("2026-12-03T07:00:00-06:00"), "7:00");
});

test("a sentence says a time with at, and a table cell starts with a capital", () => {
  assert.equal(whenAt("2026-12-04T07:00:00Z", now), "tomorrow at 7:00");
  assert.equal(whenAt("2026-12-08T07:00:00Z", now), "Tuesday at 7:00");
  assert.equal(whenAt(undefined, now), "");
  assert.equal(capital(when("2026-12-03T07:00:00Z", now)), "Today 7:00");
  assert.equal(capital("Tuesday 7:00"), "Tuesday 7:00");
});

test("the server's words for a recurrence lose each time's leading zero", () => {
  assert.equal(plainTimes("Weekdays at 07:00"), "Weekdays at 7:00");
  assert.equal(plainTimes("Every day at 00:05"), "Every day at 0:05");
  assert.equal(plainTimes("Mondays and Thursdays at 18:30"), "Mondays and Thursdays at 18:30");
  assert.equal(plainTimes("Every day at 10:05"), "Every day at 10:05");
  assert.equal(plainTimes("Once, on Mon 2 Feb 2026 at 09:15"), "Once, on Mon 2 Feb 2026 at 9:15");
  assert.equal(plainTimes("Every hour at 5 past"), "Every hour at 5 past");
  assert.equal(plainTimes(""), "");
});

test("a run's last word in the list, and why it was late, use the same times", () => {
  assert.deepEqual(lastSaid(run({ status: "failed", started: "2026-11-27T07:00:02Z" }), now), { label: "Failed Friday", tone: "bad" });
  assert.deepEqual(lastSaid(run({}), now), { label: "Done today", tone: "ok" });
  assert.equal(lastSaid(undefined, now), null);
  assert.equal(
    why(run({ late: true, late_reason: "stopped", missed: 1 })),
    "Missed at 7:00 because Keystone was not running. Ran once when it was back.",
  );
  assert.equal(runTime(run({})), "2026-12-03T07:00:00Z");
  assert.equal(runTime(run({ trigger: "now", started: "2026-12-03T09:14:00Z" })), "2026-12-03T09:14:00Z");
});

const connectors = "/settings/connectors";

test("no strip unless the latest run failed", () => {
  assert.equal(failedStrip([], connectors, now), null);
  assert.equal(failedStrip([run({})], connectors, now), null);
  assert.equal(failedStrip([run({ status: "running" })], connectors, now), null);
  assert.equal(failedStrip([run({ status: "stopped", error: "You stopped it." })], connectors, now), null);
  assert.equal(failedStrip([run({ status: "failed", waiting: true })], connectors, now), null, "a run that waits for an answer says so in its row");
  assert.equal(failedStrip([run({}), run({ id: "r0", status: "failed" })], connectors, now), null, "an older failure is in the table, not the strip");
  assert.equal(pill(run({ status: "failed" })).label, "Failed");
});

test("a run that failed for a reason of its own says it, and offers only Run it again", () => {
  const failed = run({ status: "failed", error: "the model could not be reached" });
  assert.deepEqual(failedStrip([failed], null, now), { says: "Today's run failed. The model could not be reached.", reconnect: "" });
  assert.deepEqual(
    failedStrip([failed], connectors, now),
    { says: "Today's run failed. The model could not be reached.", reconnect: "" },
    "Google's sign-in being gone is not why this run failed",
  );
  assert.deepEqual(failedStrip([run({ status: "failed" })], null, now), { says: "Today's run failed.", reconnect: "" });
});

test("Reconnect Google is offered only while the server says Google's sign-in is gone", () => {
  const gone = run({ status: "failed", error: "Google no longer accepts your sign-in: connect Google again on Settings, Connectors" });
  assert.deepEqual(failedStrip([gone], connectors, now), { says: "Today's run failed. Google needs you to sign in again.", reconnect: connectors });
  assert.deepEqual(
    failedStrip([gone], null, now),
    { says: "Today's run failed. Google no longer accepts your sign-in: connect Google again on Settings, Connectors.", reconnect: "" },
    "without the server's word the strip says the run's own reason",
  );
  assert.deepEqual(
    failedStrip([run({ status: "failed" })], connectors, now),
    { says: "Today's run failed. Google needs you to sign in again.", reconnect: connectors },
    "a run that gave no reason, while Google's sign-in is gone",
  );
  assert.equal(failedStrip([run({ status: "failed", error: "Gmail could not be read." })], connectors, now)?.reconnect, connectors);
});

test("the strip names the day of the run as its row does", () => {
  const on = (due: string) => failedStrip([run({ status: "failed", due })], null, now)?.says;
  assert.equal(on("2026-12-02T07:00:00Z"), "Yesterday's run failed.");
  assert.equal(on("2026-12-01T07:00:00Z"), "Tuesday's run failed.");
  assert.equal(on("2026-11-20T07:00:00Z"), "The run on Friday 20 Nov failed.");
  assert.equal(on("not a time"), "The latest run failed.");
  const byHand = run({ status: "failed", trigger: "now", due: "2026-12-02T07:00:00Z", started: "2026-12-03T09:14:00Z" });
  assert.equal(failedStrip([byHand], null, now)?.says, "Today's run failed.", "a run started by Run now is listed under when it started");
});

test("Google's sign-in is known from the new chat screen's own button, and nothing else", () => {
  const answer = (suggestions: unknown[]) => readSuggestions({ on: true, suggestions });
  const reconnect = { kind: "needs_you", source: "connector", label: "Reconnect Google", says: "The sign-in for Google no longer works.", action: { type: "open", to: connectors } };
  assert.equal(googleReconnect(answer([reconnect])), connectors, "its own link is where the strip's button goes");
  assert.equal(googleReconnect(answer([{ ...reconnect, label: "Reconnect Harbour notes" }])), null, "another connector is not Google");
  assert.equal(googleReconnect(answer([{ kind: "needs_you", source: "schedule", label: "Morning brief failed", says: "", action: { type: "open", to: "/scheduled" } }])), null);
  assert.equal(googleReconnect(answer([{ kind: "run", source: "schedule", label: "Run my morning brief", says: "", action: { type: "run_schedule", schedule_id: "s1" } }])), null);
  assert.equal(googleReconnect(answer([])), null);
  assert.equal(googleReconnect(readSuggestions({ on: false, suggestions: [reconnect] })), null, "with suggestions off the server says nothing");
});

test("how often reads in a few words, on the person's clock", () => {
  assert.equal(repeats({ kind: "daily", time: "05:34" }, true), "Daily at 5:34 AM");
  assert.equal(repeats({ kind: "daily", time: "18:30" }, false), "Daily at 18:30");
  assert.equal(repeats({ kind: "weekdays", time: "00:05" }, true), "Weekdays at 12:05 AM");
  assert.equal(repeats({ kind: "weekly", time: "12:00", days: ["thu", "mon"] }, true), "Weekly on Mon and Thu at 12:00 PM");
  assert.equal(repeats({ kind: "weekly", time: "07:00", days: ["mon", "wed", "sun"] }, false), "Weekly on Mon, Wed and Sun at 7:00");
  assert.equal(repeats({ kind: "monthly", time: "09:00", day: 22 }, true), "Monthly on the 22nd at 9:00 AM");
  assert.equal(repeats({ kind: "hourly", minute: 0 }, true), "Hourly");
  assert.equal(repeats({ kind: "hourly", minute: 15 }, true), "Hourly at 15 past");
  assert.equal(repeats({ kind: "once", date: "2026-12-24", time: "09:00" }, true), "Once on 24 Dec 2026 at 9:00 AM");
  assert.deepEqual([1, 2, 3, 4, 11, 12, 13, 21, 22, 23, 30, 31].map(ordinal), ["1st", "2nd", "3rd", "4th", "11th", "12th", "13th", "21st", "22nd", "23rd", "30th", "31st"]);
});

test("the next run, or why there is none", () => {
  const s = { enabled: true, held: false, next: "2026-12-04T07:00:00Z", recurrence: { kind: "daily" as const, time: "07:00" } };
  assert.equal(nextSays(s, now, true), "Tomorrow at 7:00 AM");
  assert.equal(nextSays(s, now, false), "Tomorrow at 7:00");
  assert.equal(nextSays({ ...s, enabled: false }, now), "Paused");
  assert.equal(nextSays({ ...s, held: true }, now), "Held");
  assert.equal(nextSays({ ...s, next: undefined, recurrence: { kind: "once" } }, now), "Its time has passed");
});

test("a run's line says how it went, when, how long and what it cost", () => {
  const done = run({ due: "2026-12-03T07:00:00Z", began: "2026-12-03T07:00:01Z", ended: "2026-12-03T07:00:49Z", spent_micros: 40000 });
  assert.equal(runLine(done, true), "Done · 7:00 AM · 48 s · $0.04");
  assert.equal(runLine({ ...done, spent_micros: 0 }, false), "Done · 7:00 · 48 s");
});

test("pausing scheduled runs: the words, and how long the toast stays", () => {
  assert.equal(pausedWords.pause, "Pause scheduled runs");
  assert.equal(pausedWords.resume, "Resume scheduled runs");
  assert.equal(pausedWords.toast, "Scheduled runs are paused. Nothing is lost.");
  assert.match(pausedWords.line, /^Scheduled runs are paused\./);
  assert.equal(toastStays(8000), 8000);
  for (const none of [undefined, 0, -5, Number.NaN, Number.POSITIVE_INFINITY]) assert.equal(toastStays(none), 0, `${none} shows no toast`);

  // The time is a setting, and its default reads as a time.
  const file = JSON.parse(readFileSync(new URL("../../../settings/interface.json", import.meta.url), "utf8")) as { settings: { key: string; type: string; default: string; scope: string }[] };
  const setting = file.settings.find((s) => s.key === "interface.scheduled_pause_toast");
  assert.ok(setting, "interface.scheduled_pause_toast is in the registry");
  assert.equal(setting.type, "duration");
  assert.ok(toastStays(durationMs(setting.default)) > 0, "its default shows the toast");

  const screen = readFileSync(new URL("../src/Scheduled.tsx", import.meta.url), "utf8");
  assert.match(screen, /value\("interface\.scheduled_pause_toast"\)/, "the screen reads the setting");
  assert.doesNotMatch(screen, /"Pause all"|"Resume all"/, "the old words are gone");
  assert.match(screen, /className="sched-toast-undo" disabled=\{holding\} onClick=\{toast\.undo\}/, "Undo is the toast's own");
  assert.match(screen, /says: pausedWords\.toast, undo: \(\) => void hold\(false\)/, "Undo after Pause scheduled runs resumes them");
  assert.match(screen, /says: pausedOne\(s\.name\),\s*undo: \(\) => \{\s*setToast\(null\);\s*setScheduleEnabled\(s\.id, true\)/, "Undo after one task's switch turns it on again");
  assert.match(screen, /if \(s\.enabled\) onPaused\(s\)/, "only turning a task off shows the toast");
  assert.match(screen, /className="sched-paused-resume" disabled=\{holding\} onClick=\{\(\) => void hold\(false\)\}/, "the line that stays has its own way back");
});

test("the screen's styles are drawn from the tokens", () => {
  const css = readFileSync(new URL("../src/scheduled.css", import.meta.url), "utf8");
  assert.doesNotMatch(css.replace(/\/\*[\s\S]*?\*\//g, ""), /#[0-9a-fA-F]{3,8}\b|rgb\(|hsl\(/, "no colour is written out");
  assert.match(css, /\.sched-head \{[^}]*border-bottom: 3px double var\(--c2\)/, "the double copper rule under the page header");
  assert.match(css, /\.sched-toast \{[^}]*background: var\(--key\);[^}]*color: var\(--page\)/);
  assert.match(css, /\.sched-failed-says \{[^}]*color: var\(--err\)/);
  assert.match(css, /\.sched-card \{[^}]*background: var\(--raised\)/);
  assert.doesNotMatch(css, /text-transform: uppercase/, "labels are in sentence case");
  assert.match(css, /@media \(max-width: 760px\)/);
});

test("a banner at the top names each other task whose latest run failed", () => {
  const list = [
    { id: "a", name: "Morning brief", last_run: run({ status: "failed", error: "gmail sign-in expired" }) },
    { id: "b", name: "Harbour notes", last_run: run({ status: "failed", error: "the budget for this run ran out" }) },
    { id: "c", name: "Tide table", last_run: run({}) },
    { id: "d", name: "Never run" },
  ];
  const got = failedBanners(list, "", connectors, now);
  assert.deepEqual(
    got.map((b) => b.id),
    ["a", "b"],
    "only the failed ones",
  );
  assert.equal(got[0].says, "Morning brief: today's run failed. Google needs you to sign in again.");
  assert.equal(got[0].reconnect, connectors);
  assert.equal(got[1].says, "Harbour notes: today's run failed. The budget for this run ran out.");
  assert.equal(got[1].reconnect, "", "no Google button for another reason");
  assert.deepEqual(
    failedBanners(list, "a", connectors, now).map((b) => b.id),
    ["b"],
    "the chosen task's own strip is under its head, not at the top",
  );
  const friday = [{ id: "e", name: "Weekly sums", last_run: run({ status: "failed", due: "2026-11-27T07:00:00Z", error: "no model answered" }) }];
  assert.equal(failedBanners(friday, "", null, now)[0].says, "Weekly sums: Friday's run failed. No model answered.", "a weekday keeps its capital");
});

test("pausing one task: the toast says which", () => {
  assert.equal(pausedOne("Morning brief"), "Morning brief is paused. Nothing is lost.");
});

// An embedding model, or a decision model, answers no chat, so the form
// for a scheduled task does not offer it (decision 0630).
test("a scheduled task is offered only models that answer a chat", async () => {
  const { runsTasks } = await import("../src/schedules.ts");
  assert.equal(runsTasks(undefined), true);
  assert.equal(runsTasks(["tools", "vision"]), true);
  assert.equal(runsTasks(["embedding"]), false);
  assert.equal(runsTasks(["tools", "decision"]), false);
  const read = (name: string) => readFileSync(new URL(`../src/${name}`, import.meta.url), "utf8");
  assert.match(read("ModelSelect.tsx"), /runsTasks\(m\.entry\.capabilities\)/, "the choice asks it of each model");
  // Decision 1094: the one choice is the form's and Edit's, and a picked model goes along when a task is made scheduled.
  for (const name of ["ScheduleForm.tsx", "TaskActions.tsx"]) assert.match(read(name), /<ModelSelect value=\{model\}/, name);
  assert.match(read("TaskActions.tsx"), /model: task\.model/);
  assert.doesNotMatch(read("ScheduleForm.tsx"), /listModels/);
});
