// The words of the Today page (P22-07, P22-09). Every line is invented.
import { test } from "node:test";
import assert from "node:assert/strict";
import type { BriefItem, StateItem } from "../src/briefCalls.ts";
import { besideWords, cardWords, checkChoices, checkWords, clock, daysUntil, leftIn, leftWords, longDay, markWords, nearDay, noBriefWords, partsOf, saidWords, sourcesWords, stateGroups, stopChoices, underWords, useWords, waitingIn } from "../src/todayWords.ts";

const today = "2026-12-02"; // a Wednesday
const item = (over: Partial<BriefItem>): BriefItem => ({ kind: "due", ref: "r", line: "Send the lease", ...over });
const row = (over: Partial<StateItem>): StateItem => ({ id: "s", kind: "promise", words: "send the lease", owes: "me", status: "open", source: "chat", stated: true, confirmed: true, sensitive: false, ...over });

test("days are said from today", () => {
  assert.equal(longDay(today), "Wednesday, December 2");
  for (const [day, says] of [["2026-12-02", "today"], ["2026-12-03", "tomorrow"], ["2026-12-01", "yesterday"], ["2026-11-28", "4 days ago"], ["2026-12-05", "Saturday"], ["2026-12-20", "Dec 20"], ["2027-01-04", "Jan 4, 2027"], ["2026-08-01", "Aug 1"]]) assert.equal(nearDay(day, today), says, day);
  assert.equal(daysUntil("2027-03-15", "2027-03-13"), 2, "a change of the clocks is no day");
  assert.equal(clock("00:05"), "12:05 AM");
  assert.equal(clock("12:00"), "12:00 PM");
  assert.equal(clock("18:30"), "6:30 PM");
});

test("a brief is drawn in parts, without what was dismissed", () => {
  const items = [item({ kind: "today", ref: "a", at: "09:00", line: "Dentist" }), item({ kind: "today", ref: "b", line: "Harbour holiday" }), item({ kind: "overdue", ref: "c", at: "2026-11-28" }), item({ kind: "due", ref: "d", at: today, tap: "done" }), item({ kind: "ask", ref: "e", tap: "dismissed" })];
  assert.deepEqual(partsOf(items).map((p) => [p.name, p.items.length]), [["On your calendar", 2], ["Due", 2]]);
  assert.deepEqual(items.map((i) => besideWords(i, today)), ["9:00 AM", "All day", "4 days ago", "today", ""]);
  assert.equal(waitingIn(items), 1);
  assert.deepEqual(partsOf([]), []);
});

test("the card says the next event and what is due, or is not there", () => {
  const items = [item({ kind: "today", ref: "a", at: "09:00", line: "Dentist" }), item({ kind: "today", ref: "b", at: "15:00", line: "Harbour committee" }), item({}), item({ ref: "f" })];
  assert.deepEqual(cardWords(items, "08:00"), { main: "9:00 AM Dentist", under: "2 things wait for you" });
  assert.deepEqual(cardWords(items, "10:00"), { main: "3:00 PM Harbour committee", under: "2 things wait for you" });
  assert.deepEqual(cardWords(items, "19:00"), { main: "2 things wait for you", under: "" });
  assert.equal(cardWords(items.slice(0, 1), "19:00"), undefined);
});

test("a day with no brief says why", () => {
  assert.equal(noBriefWords({ on: true, time: "07:00", today }, today), "Your brief is written at 7:00 AM.");
  assert.equal(noBriefWords({ on: false, time: "07:00", today }, today), "The morning brief is off.");
  assert.equal(noBriefWords({ on: true, time: "07:00", today }, "2026-12-01"), "No brief was written that day.");
});

test("a goal or promise says whose it is and when, and what is not sure is asked first", () => {
  assert.equal(underWords(row({ who: "Robin", due: "2026-11-30" }), today), "You told Robin · was due 2 days ago");
  assert.equal(underWords(row({ owes: "them", who: "Sam", due_words: "soon" }), today), "Sam told you · “soon”");
  assert.equal(underWords(row({ kind: "goal", owes: undefined, due: "2026-12-05" }), today), "Due Saturday");
  assert.equal(underWords(row({ kind: "goal", owes: undefined, stated: false }), today), "Worked out, not said outright");
  assert.deepEqual(stateGroups([row({}), row({ confirmed: false }), row({ kind: "goal" }), row({ owes: "them" })]).map((g) => g.name), ["Is this right?", "You promised", "Promised to you", "Goals"]);
});

test("what came in has its own part, and what was left out stands apart", () => {
  const items = [item({}), item({ kind: "news", ref: "1", line: "Dana needs the form." }), item({ kind: "news", ref: "2", left_out: true }), item({ kind: "news", ref: "3", left_out: true, tap: "dismissed" }), item({ kind: "note", ref: "sender/x" })];
  assert.deepEqual(partsOf(items).map((p) => [p.name, p.items.length]), [["Due", 1], ["Came in", 1], ["Turned down", 1]]);
  assert.deepEqual(leftIn(items).map((i) => i.ref), ["2"]);
  assert.equal(waitingIn(items), 2);
});

test("not again says what it stops", () => {
  const says = (over: Partial<BriefItem>) => stopChoices(item(over)).map((s) => `${s.what}:${s.label}`);
  assert.deepEqual(says({ kind: "news", can: ["thread", "sender"] }), [":This conversation", "sender:Everything from them"]);
  assert.deepEqual(says({ kind: "news", can: ["event", "sender"] }), [":This event", "sender:Everything from them"]);
  assert.deepEqual(says({ kind: "tomorrow", can: ["kind"] }), [":This event", "kind:Tomorrow's calendar"]);
  assert.deepEqual(says({ kind: "ask", can: ["kind"] }), ["kind:Questions like this"]);
  assert.deepEqual(says({ kind: "due" }), [":This"]);
  assert.deepEqual(says({ kind: "note" }), []);
});

test("the foot says when mail was read, and a message left out says why", () => {
  const read = new Date(2026, 11, 2, 7, 5).toISOString();
  assert.equal(sourcesWords({ sources: [{ name: "gmail", read }, { name: "calendar", failing: true }], unsorted: 3 }), "Mail read 7:05 AM · Calendar does not answer · 3 to be sorted");
  assert.equal(sourcesWords({ sources: [], unsorted: 0 }), "");
  const l = { id: 1, who: "Dana Fields", subject: "Offers", at: read, link: "" };
  assert.equal(leftWords({ ...l, why: "It went to a list." }), "Offers · It went to a list.");
  assert.equal(leftWords({ ...l, subject: "", unsorted: true }), "No subject · Not sorted yet");
});

test("the check asks where each message belongs, and says how it stands", () => {
  assert.equal(saidWords({ said: "file", words: "It went to a list." }), "Left out · It went to a list.");
  assert.equal(saidWords({ said: "today" }), "For the same day");
  assert.deepEqual(checkChoices({ said: "brief" }).map((v) => `${v.verdict}:${v.label}`), ["brief:Right", "file:Leave out", "today:Today"]);
  assert.equal(markWords({ said: "file", mark: "file" }), "Right");
  assert.equal(markWords({ said: "file", mark: "brief" }), "Should be: in the brief");
  const c = { marked: 0, needed: 50, passes: false, belongs: 11, filed: 1, noise: 39, through: 2 };
  assert.equal(checkWords(c), "");
  assert.equal(checkWords({ ...c, marked: 12 }), "12 of 50 marked");
  assert.equal(checkWords({ ...c, marked: 50 }), "Not good enough yet · 1 of 11 that belong were left out · 2 of 39 that don't got in");
  assert.match(checkWords({ ...c, marked: 50, passes: true }), /^Good enough to trust/);
  const u = { briefs: 1, lines: 9, done: 4, dismissed: 2, stopped: 1, wanted: 0 };
  assert.equal(useWords(u), "Last 14 days: 1 brief · 4 done · 2 dismissed · 1 not again · 0 should have been here");
  assert.equal(useWords({ ...u, briefs: 0 }), "");
});
