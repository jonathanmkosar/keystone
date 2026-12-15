# Spec: waiting, with words and songs (P10-12)

The owner, November 29, 2026: make the waiting text rotate, and let Keystone seem to sing a song, Jingle Bells, with each word lit as it is sung, and music too. "Gimmicky but fun." The item is `docs/plan/items/P10-12-waiting-words-and-songs.md`; this is what was built to it.

## When it shows

While a reply is being written and has no words yet: nothing has come, or the model is only thinking. The turning mark at the reply's foot carries a line beside it. The first words, a tool call, or the end of the turn take it away, and the tune with it. While the model thinks, the thinking box keeps its own "Thinking" line, without the mark, so the mark is only in one place.

## Words

The waiting words from `interface.wait_words`, one every `interface.wait_words_seconds`, starting with the first, each fading in. One word, or none set, shows "Thinking" and does not change.

## Songs

One line of the song at a time beside the mark. The word being sung is in copper (`--accent`), the words already sung in full colour (`--ink`), the rest quiet (`--muted`). On each note that falls on the beat a small note (♪, now and then ♫) rises from the mark and fades (`--c3`). A new line fades in.

One clock drives everything: the time since the wait began, the song's own tempo times `interface.wait_tempo`, and each note's length. The lit word, the rising notes and the tune all read it, so they stay in step with the sound on or off.

Where the song was left is kept in the browser (`localStorage`, `keystone.wait.song`, the song's id and a line). The next wait starts at the line after the last one shown, even when a wait showed only one line. After a song's last line comes the next song's first. Nothing about a wait goes to the server or the audit log.

## The tune

Off for everyone until the person turns it on, with the speaker button beside the singing line or with `interface.wait_sound`. The button is the setting: pressing it changes the person's own value of `interface.wait_sound`, so it holds on the next wait and in other browsers.

- Played with the Web Audio API: for each note a triangle wave with a quieter sine an octave above, a 12-millisecond rise and a decay of up to 1.6 seconds, a soft bell. For Jingle Bells, a short tick of high-passed noise on each beat, a light sleigh bell. All of it is made in the browser; there is no audio file and nothing is fetched.
- The AudioContext is made or resumed only in a gesture: the send (the composer's send button or Enter) or the speaker button. A page loaded in the middle of a turn stays silent until one.
- It stops when the page is hidden, and stays silent for the rest of that wait; when the first words arrive; and when the turn ends.
- `interface.wait_volume`, from 0 to 1, half by default (0.5), with a gain of eight tenths of that: heard on a phone's speaker, still gentle (decision 0955; it was 0.25 and a third of that, which a phone all but lost).
- On an iPhone the sound plays through the ring/silent switch for someone who turned the tune on (`navigator.audioSession.type = "playback"` where the browser has it), and the wake starts one silent sample inside the gesture, which iOS needs to unlock a page's sound (decision 0955).

## Accessibility

The mark and its line are one `role="status"` labelled "Keystone is working". The words and the lyrics are `aria-hidden`, and nothing announces a word. The speaker button is a toggle (`aria-pressed`) named "Play the tune". With reduced motion no notes rise, nothing fades, and the colour of a word changes at once; the line still changes and the tune still follows the person's choice.

## Settings

All in `settings/interface.json`, shown in Settings, General, under "While Keystone works".

| Key | Default | Scope | What |
| --- | --- | --- | --- |
| `interface.wait_style` | `seasonal` | person | `words`, `songs`, or `seasonal`: songs in the season, words otherwise |
| `interface.wait_season_start` | `11-25` | person | First day of the season, month and day |
| `interface.wait_season_end` | `01-06` | person | Last day, included; a season may cross New Year |
| `interface.wait_words` | Thinking, Pondering, Working it out, Looking into it, Mulling it over, Gathering thoughts, Putting it together, Weighing it up | person | The waiting words, separated by commas |
| `interface.wait_words_seconds` | `2.5` | person | Seconds for each word, half a second at least |
| `interface.wait_songs` | `jingle_bells, deck_the_halls, up_on_the_housetop, joy_to_the_world, jolly_old_saint_nicholas, silent_night` | person | Which songs, by id, in order; none known sings them all |
| `interface.wait_sound` | `false` | person | Play the tune |
| `interface.wait_volume` | `0.5` | person | The tune's volume, 0 to 1 |
| `interface.wait_tempo` | `1` | person | A multiplier on each song's tempo, read between 0.5 and 2 |
| `interface.wait_songs_allowed` | `true` | install | The admin's switch: off, words for everyone and no tune |

## The songs

Only songs whose words and tune are both in the public domain, from the item's list, and only words as their authors published them. Each is data in `web/app/src/waitSongs.ts`: its id, title, years, authors and why it is free, the public-domain score its tune was checked against, its tempo, and its lines as syllables, each with a note token (a pitch and a length in beats).

They are sung in this order, the default of `interface.wait_songs`:

| Song | Year | Words | Tune | Why it is public domain |
| --- | --- | --- | --- | --- |
| Jingle Bells | 1857 | James Lord Pierpont; the 1859 text | Pierpont, 1857 | Published 1857 and 1859; Pierpont died in 1893. |
| Deck the Halls | 1862 | Thomas Oliphant, 1862 | The Welsh air Nos Galan (eighteenth century, first printed 1794), as John Thomas set it in 1862 | Published in London in 1862; Oliphant died in 1873, Thomas in 1913. |
| Up on the Housetop | 1864 | Benjamin Russell Hanby, 1864 | Hanby, 1864 | Published by Root & Cady, Chicago, and in The Forest Choir, 1867; Hanby died in 1867. |
| Joy to the World | 1839 | Isaac Watts, 1719 | Lowell Mason's Antioch, 1839 | Watts died in 1748, Mason in 1872. |
| Jolly Old Saint Nicholas | 1874 | Emily Huntington Miller, from her poem of 1865, as printed with the tune | James Ramsey Murray, 1874 | Published 1865 and 1874; Miller died in 1913, Murray in 1905. |
| Silent Night | 1818 | Joseph Mohr, 1818; English by John Freeman Young, 1859 | Franz Xaver Gruber, 1818, in the form sung since the nineteenth century | Mohr died in 1848, Gruber in 1863, Young in 1885. |

Everything published before 1931 is in the public domain in the United States in 2026, and every author here died more than seventy years ago, which covers the rest of the world.

### The scores each tune was checked against

Every melody was set or checked note by note against a public-domain score, named in the song's `checked` field. The pitches were read off scans of the printed pages, and where a note sat between two lines the staff lines and the note head were measured on the scan.

| Song | Score |
| --- | --- |
| Jingle Bells | Henry S. Sawyer's arrangement for The Cable Co., 1911, as printed in Songs of Service, 1918 (verse and refrain); and the public-domain engraving of the refrain on Wikimedia Commons. |
| Deck the Halls | John Thomas, Welsh Melodies, volume 2 (London: Addison, Hollier and Lucas, 1862), Nos Galan, pages 139 and 140. |
| Up on the Housetop | George F. Root and B. R. Hanby, The Forest Choir (Chicago: Root & Cady, 1867), "Santa Claus", pages 184 and 185. |
| Joy to the World | The public-domain LilyPond score of Mason's Antioch on its encyclopaedia page. |
| Jolly Old Saint Nicholas | School Chimes (Cleveland: S. Brainard's Sons, 1874), number 86, page 43; and the same setting in Franklin Square Song Collection, number 1 (New York: Harper & Brothers, 1881), page 80. |
| Silent Night | The public-domain LilyPond score of Gruber's tune, in its common form, on its encyclopaedia page. |

What the checks found:

- **Jingle Bells** was written from memory, and every pitch in it matches the 1911 score; the refrain also matches the Commons engraving. Nothing was changed. The tune is the one sung since the late nineteenth century. Pierpont's 1857 print has a different refrain and two small differences in the verse ("Laughing all the way", "ride and sing"), and the encyclopaedia says the modern refrain is known from at least 1898. Two small differences between the scores were left as they were: both scores sing a high D after the first "open sleigh" ("O!" in one, a slur on "sleigh" in the other), which the song here leaves as a rest, as it is not in the words; and the 1911 score sings "o-pen" as A, G where the Commons engraving and the song here sing A, B.
- **Deck the Halls** is Oliphant's 1862 words with Thomas's 1862 tune as printed, which is a little different from the tune most people sing now: "boughs of" is on one note (F, F), "Troll the ancient Christmas carol" is dotted throughout, the third "Fa la" line (left out of later printings such as the Pennsylvania School Journal of 1877) is there, and the last "Fa la" climbs (G, D, B flat, G) before it falls. Its third "Fa la" line has eight syllables, as the score prints it under eight notes. The words are the 1862 ones, "Fill the meadcup, drain the barrel", not the later "Don we now our gay apparel".
- **Up on the Housetop** is Hanby's own first verse and chorus, from the 1867 printing he called "Santa Claus" ("Upon the house, no delay no pause, Clatter the steeds of Santa Claus"). The words most people sing now ("reindeer pause", "ho, ho, ho") are a later reworking and are not used.
- **Jolly Old Saint Nicholas** is the first verse as printed in 1874 and 1881. Both prints put "going" on one note, so it is one syllable here.

### Left out, and why

- **We Wish You a Merry Christmas.** The famous version's words and tune are, as far as can be traced, Arthur Warrell's arrangement of 1935, which may still be under copyright in the United States until 2031. The older folk versions have other tunes.
- **O Christmas Tree.** The German words and tune are free, but no English translation could be traced to an author and a year with certainty.
- Nothing still under copyright is here or ever will be: no Rudolph, Frosty, Let It Snow, All I Want for Christmas, Jingle Bell Rock. `web/app/test/waitSongs.test.ts` refuses a song not on the item's list, a year after 1930, and those titles.

## Proof

- `web/app/test/waiting.test.ts`: the clock from time to line, word and note; the season across New Year; going on from the kept line; the settings read and brought into range; the rotating words; sound never without the setting and a gesture; reduced motion turns off the rising notes; when the foot waits.
- `web/app/test/waitSongs.test.ts`: only the allowed songs, Jingle Bells among them; each names its years and why it is free, and the public-domain score its tune was checked against; every syllable has a note and every line ends; the setting's default names every song; this spec lists every song.
- `npm run build`, `npm test`, `go run ./tools/verify`, and a look on a stand-in Keystone in light and dark, at desktop and phone widths.
