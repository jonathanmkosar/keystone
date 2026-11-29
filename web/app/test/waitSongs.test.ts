// The songs Keystone sings while it works (P10-12) are public-domain songs
// only, each with its year, why it is free to use and the public-domain score
// its tune was checked against, and each is data that reads: every syllable
// has a note and every line ends.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { listOf, readSong } from "../src/waiting.ts";
import { waitSongs } from "../src/waitSongs.ts";

// The songs the item allows (docs/plan/items/P10-12-waiting-words-and-songs.md),
// by id. A song added to waitSongs.ts must be one of these, or the item, the
// spec and this list are changed first.
const allowed: Record<string, string> = {
  jingle_bells: "Jingle Bells",
  deck_the_halls: "Deck the Halls",
  we_wish_you_a_merry_christmas: "We Wish You a Merry Christmas",
  o_christmas_tree: "O Christmas Tree",
  jolly_old_saint_nicholas: "Jolly Old Saint Nicholas",
  up_on_the_housetop: "Up on the Housetop",
  joy_to_the_world: "Joy to the World",
  silent_night: "Silent Night",
};

// Songs still under copyright, which are never sung, by any id or title.
const refused = ["rudolph", "frosty", "let it snow", "all i want for christmas", "jingle bell rock", "white christmas", "winter wonderland", "sleigh ride", "santa claus is comin", "rockin' around", "holly jolly", "little drummer boy", "silver bells", "the christmas song", "last christmas"];

// Works published before 1931 are in the public domain in the United States in 2026.
const lastFreeYear = 1930;

test("only the allowed public-domain songs, Jingle Bells among them", () => {
  assert.ok(waitSongs.length > 0);
  assert.ok(waitSongs.some((s) => s.id === "jingle_bells" && s.year === 1857), "Jingle Bells (1857) is one");
  const ids = waitSongs.map((s) => s.id);
  assert.equal(new Set(ids).size, ids.length, "no song twice");
  for (const s of waitSongs) {
    assert.ok(s.id in allowed, `${s.id} is not one of the songs the item allows`);
    assert.equal(s.title, allowed[s.id]);
    const text = (s.id + " " + s.title + " " + s.lines.map((l) => l.words).join(" ")).toLowerCase();
    for (const r of refused) assert.ok(!text.includes(r), `${s.id} names ${r}, which is under copyright`);
  }
});

test("every song names its year, who wrote its words and its tune and when, and why it is public domain", () => {
  for (const s of waitSongs) {
    for (const [what, year] of [
      ["song", s.year],
      ["words", s.words.year],
      ["tune", s.tune.year],
    ] as const) {
      assert.ok(Number.isInteger(year) && year >= 1500 && year <= lastFreeYear, `${s.id}: the ${what}'s year, ${year}, is not before 1931`);
    }
    assert.ok(s.words.by.trim() !== "" && s.tune.by.trim() !== "", `${s.id} names who wrote it`);
    assert.ok(s.why.trim().length > 20 && s.why.trim().endsWith("."), `${s.id} says why it is public domain, in a sentence`);
  }
});

test("every song names the public-domain score its tune was checked against, with a year before 1931", () => {
  for (const s of waitSongs) {
    assert.ok(s.checked.trim().length > 20 && s.checked.trim().endsWith("."), `${s.id} names the score its tune was checked against, in a sentence`);
    const years = (s.checked.match(/\b1[5-9]\d\d\b/g) ?? []).map(Number);
    assert.ok(years.some((y) => y <= lastFreeYear), `${s.id}: the score it was checked against gives a year before 1931`);
  }
});

test("every song reads: a note for every syllable, every pitch and length a real one, every line ending", () => {
  for (const s of waitSongs) {
    const { song, problems } = readSong(s);
    assert.deepEqual(problems, [], `${s.id} reads`);
    assert.ok(song);
    assert.ok(s.bpm >= 40 && s.bpm <= 240, `${s.id}'s tempo is one a person can sing`);
    for (const [i, line] of song.lines.entries()) {
      assert.ok(line.words.length > 0, `${s.id} line ${i + 1} has words`);
      for (const w of line.words) assert.ok(w.notes.length > 0, `${s.id} line ${i + 1}: "${w.text}" has a note`);
      // A line ends: its length is its notes and its rest, and a line no
      // longer than a few bars, so the line on the screen keeps up.
      const last = line.notes[line.notes.length - 1];
      assert.ok(line.beats >= last.start + last.beats, `${s.id} line ${i + 1} ends after its last note`);
      assert.ok(line.beats <= 16, `${s.id} line ${i + 1} is ${line.beats} beats, too long for one line`);
      // Within a voice's range, from G3 to A5.
      for (const n of line.notes) assert.ok(n.midi >= 55 && n.midi <= 81, `${s.id} line ${i + 1} has a note out of a voice's range`);
    }
  }
});

test("the setting's default names every song, and its description names their years", () => {
  const file = JSON.parse(readFileSync(fileURLToPath(new URL("../../../settings/interface.json", import.meta.url)), "utf8")) as { settings: { key: string; default: string; description: string }[] };
  const setting = file.settings.find((s) => s.key === "interface.wait_songs");
  assert.ok(setting);
  assert.deepEqual(listOf(setting.default), waitSongs.map((s) => s.id));
  for (const s of waitSongs) {
    assert.ok(setting.description.includes(s.id), `the description names ${s.id}`);
    assert.ok(setting.description.includes(String(s.year)) || setting.description.includes(String(s.words.year)), `the description gives ${s.id}'s year`);
  }
});

test("the spec lists every song with its year and why it is public domain", () => {
  const spec = readFileSync(fileURLToPath(new URL("../../../docs/plan/SPEC-waiting-words-and-songs.md", import.meta.url)), "utf8");
  for (const s of waitSongs) {
    assert.ok(spec.includes(s.title), `the spec names ${s.title}`);
    assert.ok(spec.includes(String(s.year)), `the spec gives ${s.title}'s year`);
  }
});
