# 0951. Songs are data, one note per syllable, only from the item's list, and a test holds them to it

November 29, 2026 · decided in P10-12

## The question

How are the songs kept, and how is "public-domain songs only" made to hold after this item?

## The decision

- **`web/app/src/waitSongs.ts`, a file of data that imports nothing.** Each song: an id, a title, the year it first appeared, who wrote its words and its tune and when, a sentence on why it is public domain, its tempo, whether it has sleigh bells, and its lines. A line is its words with syllables split by `/`, and one note token per syllable: a pitch (`D4`, `F#4`), a length in beats after a star (`E4*3`), and several notes joined by `+` when one syllable carries them. A line may end with a rest.
- **`readSong` in `waiting.ts`** turns that into words with their start and end beats and their notes, and lists what is wrong: a syllable without a note, a pitch that is not one, a length that is not a number.
- **`web/app/test/waitSongs.test.ts`** refuses a song whose id is not on the item's list, a year after 1930 for the song, its words or its tune, a song without its authors or its reason, a song that does not read, a note out of a voice's range, a line longer than sixteen beats, and the titles of well-known songs still under copyright. It also checks that the setting's default names every song and that the spec lists each with its year.
- **Three songs to start**: Jingle Bells (1857), Joy to the World (1719, tune 1839) and Silent Night (1818, English 1859). Two tunes were checked against public-domain scores; the spec says which, and why the others on the list were left for later.

## Why

- Data a test can read is the only way a rule like "public domain only" survives the next person adding a song.
- One token per syllable keeps the words and the tune in step by construction: the lit word is the word whose notes are sounding.
- A wrong note would be sung at every wait, so a song goes in only with its tune checked.

## What it costs

- The item's list is in the test as well as in the item, so adding a song from outside it means changing both, on purpose.
- We Wish You a Merry Christmas is left out though the item allows it: its famous form traces to a 1935 arrangement. The spec says so.
