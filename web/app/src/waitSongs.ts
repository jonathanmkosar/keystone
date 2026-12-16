// The songs Keystone sings while a reply has no words yet (P10-12). They are
// data, not code: each song's lines, each line's words split into syllables
// with "/", and one note token for each syllable. waiting.ts reads them, and
// web/app/test/waitSongs.test.ts checks that every syllable has a note, every
// line ends, and every song is one of the public-domain songs the item allows,
// with its year and why it is free to use.
//
// Only songs whose words and tune are both in the public domain are here, and
// only words as their authors published them: nothing from a modern
// arrangement. docs/plan/SPEC-waiting-words-and-songs.md lists each one.
//
// A note token is a pitch with an optional length in beats after a star:
// "D4" is one beat of the D above middle C, "E4*3" three beats of E, "C5*.5"
// half a beat. Notes joined with "+" are sung on one syllable, as "Si" of
// "Silent" is sung on two. A line's rest, in beats, is the pause after it.
//
// This file imports nothing, so Node's own test runner reads it as it is
// (decision 0501).

/** Who made one part of a song, and when it was first published. */
export type Credit = { by: string; year: number };

export type SongSource = {
  /** The id the setting interface.wait_songs names it by. */
  id: string;
  title: string;
  /** The year the song first appeared. words and tune say when each part sung here was published. */
  year: number;
  words: Credit;
  tune: Credit;
  /** Why it is in the public domain, in a sentence or two. */
  why: string;
  /** The public-domain score the tune here was checked against, note by note, with its year. */
  checked: string;
  /** Beats, which are quarter notes, a minute, at a tempo of 1. */
  bpm: number;
  /** A light sleigh-bell tick on each beat while the tune plays. */
  bells: boolean;
  lines: { words: string; notes: string; rest?: number }[];
};

export const waitSongs: SongSource[] = [
  {
    id: "jingle_bells",
    title: "Jingle Bells",
    year: 1857,
    words: { by: "James Lord Pierpont, the 1859 text", year: 1859 },
    tune: { by: "James Lord Pierpont", year: 1857 },
    why: "Published in Boston in 1857 as \"One Horse Open Sleigh\" and in 1859 under its present name; Pierpont died in 1893. The words are the 1859 text.",
    checked: "The verse and refrain in Henry S. Sawyer's arrangement for The Cable Co. (1911), as printed in Songs of Service (1918), and the refrain in the public-domain engraving on Wikimedia Commons (\"Jingle Bells refrain vector.svg\"). The tune is the form sung since the late nineteenth century; Pierpont's 1857 refrain was a different one.",
    bpm: 150,
    bells: true,
    lines: [
      { words: "Dash/ing through the snow,", notes: "D4 B4 A4 G4 D4*3" },
      { words: "In a one-/horse o/pen sleigh,", notes: "D4*.5 D4*.5 D4 B4 A4 G4 E4*4" },
      { words: "O'er the fields we go,", notes: "E4 C5 B4 A4 F#4*4" },
      { words: "Laugh/ing all the way;", notes: "D5 D5 C5 A4 B4*4" },
      { words: "Bells on bob tail ring,", notes: "D4 B4 A4 G4 D4*4" },
      { words: "Mak/ing spir/its bright;", notes: "D4 B4 A4 G4 E4*3" },
      { words: "What fun it is to ride and sing", notes: "E4 E4 C5 B4 A4 D5 D5 D5" },
      { words: "A sleigh/ing song to/night!", notes: "D5 E5 D5 C5 A4 G4*2", rest: 2 },
      { words: "Jin/gle bells, jin/gle bells,", notes: "B4 B4 B4*2 B4 B4 B4*2" },
      { words: "Jin/gle all the way;", notes: "B4 D5 G4*1.5 A4*.5 B4*4" },
      { words: "Oh, what fun it is to ride", notes: "C5 C5 C5*1.5 C5*.5 C5 B4 B4" },
      { words: "In a one-/horse o/pen sleigh.", notes: "B4*.5 B4*.5 B4 A4 A4 B4 A4*2", rest: 2 },
      { words: "Jin/gle bells, jin/gle bells,", notes: "B4 B4 B4*2 B4 B4 B4*2" },
      { words: "Jin/gle all the way;", notes: "B4 D5 G4*1.5 A4*.5 B4*4" },
      { words: "Oh, what fun it is to ride", notes: "C5 C5 C5*1.5 C5*.5 C5 B4 B4" },
      { words: "In a one-/horse o/pen sleigh!", notes: "B4*.5 B4*.5 D5 D5 C5 A4 G4*4", rest: 2 },
    ],
  },
  {
    // The 1862 setting as printed, which differs a little from the tune
    // most sing now: "boughs of" on one note, the third "Fa la" line that
    // later printings dropped, the last "Fa la" rising before it falls.
    id: "deck_the_halls",
    title: "Deck the Halls",
    year: 1862,
    words: { by: "Thomas Oliphant", year: 1862 },
    tune: { by: "the Welsh air Nos Galan, as John Thomas set it in Welsh Melodies; the air was first printed by Edward Jones in 1794", year: 1862 },
    why: "Oliphant's English words were published with Thomas's setting of the eighteenth-century Welsh air Nos Galan in London in 1862, in volume 2 of Welsh Melodies; Oliphant died in 1873 and Thomas in 1913.",
    checked: "John Thomas, Welsh Melodies, with Welsh and English Poetry, volume 2 (London: Addison, Hollier and Lucas, 1862), Nos Galan, pages 139 and 140, the voice part with Oliphant's words under it.",
    bpm: 132,
    bells: false,
    lines: [
      { words: "Deck the hall with boughs of hol/ly,", notes: "C5*1.5 Bb4*.5 A4 G4 F4 F4 A4 F4" },
      { words: "Fa, la, la, la, la, la, la, la, la!", notes: "G4*.5 A4*.5 Bb4*.5 G4*.5 A4*1.5 G4*.5 F4 E4 F4*2" },
      { words: "'Tis the sea/son to be jol/ly:", notes: "C5*1.5 Bb4*.5 A4 G4 F4 F4 A4 F4" },
      { words: "Fa, la, la, la, la, la, la, la, la!", notes: "G4*.5 A4*.5 Bb4*.5 G4*.5 A4*1.5 G4*.5 F4 E4 F4*2" },
      { words: "Fill the mead/cup, drain the bar/rel,", notes: "G4*1.5 A4*.5 Bb4 G4 A4*1.5 Bb4*.5 C5 G4" },
      { words: "Fa, la, la, la, la, la, la, la!", notes: "A4 A4*.5 Bb4*.5 C5 F5 E5 D5 C5*2" },
      { words: "Troll the an/cient Christ/mas car/ol.", notes: "C5*1.5 Bb4*.5 A4*1.5 G4*.5 F4*1.5 G4*.5 A4 F4" },
      { words: "Fa, la, la, la, la, la, la, la, la!", notes: "G4*.5 D5*.5 Bb4*.5 G4*.5 C5*1.5 Bb4*.5 A4 G4 F4*2", rest: 2 },
    ],
  },
  {
    // Hanby's own words and tune, which he called "Santa Claus"; the words
    // most sing now ("reindeer pause", "ho, ho, ho") came later.
    id: "up_on_the_housetop",
    title: "Up on the Housetop",
    year: 1864,
    words: { by: "Benjamin Russell Hanby", year: 1864 },
    tune: { by: "Benjamin Russell Hanby", year: 1864 },
    why: "Hanby wrote words and tune in 1864; Root & Cady of Winnipeg published them, first in Our Song Birds and again in The Forest Choir in 1867. Hanby died in 1867.",
    checked: "George F. Root and B. R. Hanby, The Forest Choir (Winnipeg: Root & Cady, 1867), pages 184 and 185, as \"Santa Claus\", the first verse and the chorus.",
    bpm: 96,
    bells: false,
    lines: [
      { words: "Up/on the house, no de/lay no pause,", notes: "C5*.5 C5*.25 C5*.25 C5*.5 A4*.25 A4*.25 F4*.5 A4*.5 C5" },
      { words: "Clat/ter the steeds of San/ta Claus;", notes: "D5*.5 D5*.25 D5*.25 C5*.5 A4*.5 G4*.5 C5*.5 C5" },
      { words: "Down thro' the chim/ney with loads of toys,", notes: "C5*.5 C5*.25 C5*.25 C5*.5 A4*.25 A4*.25 F4*.5 A4*.5 C5" },
      { words: "Ho for the lit/tle ones, Christ/mas joys.", notes: "D5*.5 D5*.25 D5*.25 C5*.25 A4*.25 A4*.5 G4*.5 C5*.5 F4" },
      { words: "O! O! O! Who would/n't go,", notes: "C5*.5 C5*.5 C5 Bb4*.5 Bb4*.25 D5*.25 G4" },
      { words: "O! O! O! Who would/n't go.", notes: "Bb4*.5 Bb4*.5 Bb4 A4*.5 A4*.25 C5*.25 F4" },
      { words: "Up/on the house/top, click! click! click!", notes: "C5*.5 C5*.25 C5*.25 C5*.5 A4*.5 Bb4*.5 D5*.5 C5" },
      { words: "Down thro' the chim/ney with good St. Nick.", notes: "D5*.5 D5*.25 D5*.25 C5*.5 A4*.25 A4*.25 G4*.5 C5*.5 F4", rest: 2 },
    ],
  },
  {
    id: "joy_to_the_world",
    title: "Joy to the World",
    year: 1839,
    words: { by: "Isaac Watts", year: 1719 },
    tune: { by: "Lowell Mason, as Antioch", year: 1839 },
    why: "The words are from Watts's The Psalms of David Imitated (1719), and the tune from Mason's The Modern Psalmist (1839); Watts died in 1748 and Mason in 1872.",
    checked: "The public-domain LilyPond score of Mason's Antioch (1839) on the encyclopaedia's Joy to the World page.",
    bpm: 100,
    bells: false,
    lines: [
      { words: "Joy to the world! the Lord is come;", notes: "D5 C#5*.75 B4*.25 A4*1.5 G4*.5 F#4 E4 D4*1.5" },
      { words: "Let earth re/ceive her King;", notes: "A4*.5 B4*1.5 B4*.5 C#5*1.5 C#5*.5 D5*3.5" },
      { words: "Let ev/'ry heart pre/pare him room,", notes: "D5*.5 D5*.5 C#5*.5 B4*.5 A4*.5 A4*.75 G4*.25 F#4*.5" },
      { words: "And heav'n and na/ture sing,", notes: "D5*.5 D5*.5+C#5*.5 B4*.5 A4*.5 A4*.75+G4*.25 F#4*.5" },
      { words: "And heav'n and na/ture sing,", notes: "F#4*.5 F#4*.5 F#4*.5 F#4*.5 F#4*.25+G4*.25 A4*1.5" },
      { words: "And heav'n and na/ture sing,", notes: "G4*.25+F#4*.25 E4*.5 E4*.5 E4*.5 E4*.25+F#4*.25 G4*1.5" },
      { words: "And heav/en, and heav/en, and na/ture sing.", notes: "F#4*.25+E4*.25 F#4*.5+D5 B4*.5 A4*.75 G4*.25 F#4*.5 G4*.5 F#4 E4 D4*2", rest: 2 },
    ],
  },
  {
    // "going" is one note in both printings, so it is one syllable here.
    id: "jolly_old_saint_nicholas",
    title: "Jolly Old Saint Nicholas",
    year: 1874,
    words: { by: "Emily Huntington Miller, from her poem \"Lilly's Secret\", as printed with the tune in 1874", year: 1865 },
    tune: { by: "James Ramsey Murray", year: 1874 },
    why: "Miller's poem appeared in The Little Corporal in December 1865, and the song with Murray's tune in School Chimes (Cleveland: S. Brainard's Sons, 1874); Miller died in 1913 and Murray in 1905.",
    checked: "School Chimes (Cleveland: S. Brainard's Sons, 1874), number 86, page 43, and the same setting in J. P. McCaskey's Franklin Square Song Collection, number 1 (New York: Harper & Brothers, 1881), page 80.",
    bpm: 108,
    bells: false,
    lines: [
      { words: "Jol/ly old Saint Nich/o/las, Lean your ear this way!", notes: "C#5*.5 C#5*.5 C#5*.5 C#5*.5 B4*.5 B4*.5 B4 A4*.5 A4*.5 A4*.5 A4*.5 C#5*2" },
      { words: "Don't you tell a sin/gle soul What I'm going to say;", notes: "F#4*.5 F#4*.5 F#4*.5 F#4*.5 E4*.5 E4*.5 A4 G#4*.5 A4*.5 B4*.5 C#5*.5 B4*2" },
      { words: "Christ/mas Eve is com/ing soon; Now, you dear old man,", notes: "C#5*.5 C#5*.5 C#5*.5 C#5*.5 B4*.5 B4*.5 B4 A4*.5 A4*.5 A4*.5 A4*.5 C#5*2" },
      { words: "Whis/per what you'll bring to me; Tell me if you can.", notes: "F#4*.5 F#4*.5 F#4*.5 F#4*.5 E4*.5 E4*.5 A4 B4*.5 A4*.5 B4*.5 C#5*.5 A4*2", rest: 2 },
    ],
  },
  {
    id: "silent_night",
    title: "Silent Night",
    year: 1818,
    words: { by: "Joseph Mohr, in English by John Freeman Young", year: 1859 },
    tune: { by: "Franz Xaver Gruber", year: 1818 },
    why: "Mohr wrote the words and Gruber the tune in 1818, and Young published this English translation in 1859; they died in 1848, 1863 and 1885. The tune is the form sung since the nineteenth century.",
    checked: "The public-domain LilyPond score of Gruber's tune (1818), in its common form, on the encyclopaedia's Silent Night page.",
    bpm: 72,
    bells: false,
    lines: [
      { words: "Si/lent night, ho/ly night,", notes: "A4*.75+B4*.25 A4*.5 F#4*1.5 A4*.75+B4*.25 A4*.5 F#4*1.5" },
      { words: "All is calm, all is bright", notes: "E5 E5*.5 C#5*1.5 D5 D5*.5 A4*1.5" },
      { words: "Round yon vir/gin moth/er and child.", notes: "B4 B4*.5 D5*.75+C#5*.25 B4*.5 A4*.75 B4*.25 A4*.5 F#4*1.5" },
      { words: "Ho/ly in/fant so ten/der and mild,", notes: "B4 B4*.5 D5*.75 C#5*.25 B4*.5 A4*.75 B4*.25 A4*.5 F#4*1.5" },
      { words: "Sleep in heav/en/ly peace,", notes: "E5 E5*.5 G5*.75 E5*.25 C#5*.5 D5*1.5+F#5", rest: 0.5 },
      { words: "Sleep in heav/en/ly peace.", notes: "D5*.75+A4*.25 F#4*.5 A4*.75 G4*.25 E4*.5 D4*2.5", rest: 1.5 },
    ],
  },
];
