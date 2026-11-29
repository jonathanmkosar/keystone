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
- `interface.wait_volume`, from 0 to 1, quiet by default (0.25, and a gain of a third of that).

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
| `interface.wait_songs` | `jingle_bells, joy_to_the_world, silent_night` | person | Which songs, by id, in order; none known sings them all |
| `interface.wait_sound` | `false` | person | Play the tune |
| `interface.wait_volume` | `0.25` | person | The tune's volume, 0 to 1 |
| `interface.wait_tempo` | `1` | person | A multiplier on each song's tempo, read between 0.5 and 2 |
| `interface.wait_songs_allowed` | `true` | install | The admin's switch: off, words for everyone and no tune |

## The songs

Only songs whose words and tune are both in the public domain, from the item's list, and only words as their authors published them. Each is data in `web/app/src/waitSongs.ts`: its id, title, years, authors and why it is free, its tempo, and its lines as syllables, each with a note token (a pitch and a length in beats).

| Song | Year | Words | Tune | Why it is public domain |
| --- | --- | --- | --- | --- |
| Jingle Bells | 1857 | James Lord Pierpont; the 1859 text | Pierpont, 1857 | Published 1857 and 1859; Pierpont died in 1893. |
| Joy to the World | 1839 | Isaac Watts, 1719 | Lowell Mason's Antioch, 1839 | Watts died in 1748, Mason in 1872. |
| Silent Night | 1818 | Joseph Mohr, 1818; English by John Freeman Young, 1859 | Franz Xaver Gruber, 1818, in the form sung since the nineteenth century | Mohr died in 1848, Gruber in 1863, Young in 1885. |

Everything published before 1931 is in the public domain in the United States in 2026, and every author here died more than seventy years ago, which covers the rest of the world.

The melodies of Joy to the World and Silent Night were checked against the public-domain scores on their encyclopaedia pages (Mason's 1839 Antioch, and Gruber's tune in its common form). Jingle Bells is the tune as it is sung, set note by note from the familiar 1857 melody.

### Left out, and why

- **We Wish You a Merry Christmas.** The famous version's words and tune are, as far as can be traced, Arthur Warrell's arrangement of 1935, which may still be under copyright in the United States until 2031. The older folk versions have other tunes.
- **O Christmas Tree.** The German words and tune are free, but no English translation could be traced to an author and a year with certainty.
- **Deck the Halls, Jolly Old Saint Nicholas, Up on the Housetop.** Free to use, but no public-domain score was at hand to check the tune against while this was built, and a wrong note would be sung every time. Each can be added as data with its score beside it.
- Nothing still under copyright is here or ever will be: no Rudolph, Frosty, Let It Snow, All I Want for Christmas, Jingle Bell Rock. `web/app/test/waitSongs.test.ts` refuses a song not on the item's list, a year after 1930, and those titles.

## Proof

- `web/app/test/waiting.test.ts`: the clock from time to line, word and note; the season across New Year; going on from the kept line; the settings read and brought into range; the rotating words; sound never without the setting and a gesture; reduced motion turns off the rising notes; when the foot waits.
- `web/app/test/waitSongs.test.ts`: only the allowed songs, Jingle Bells among them; each names its years and why it is free; every syllable has a note and every line ends; the setting's default names every song; this spec lists every song.
- `npm run build`, `npm test`, `go run ./tools/verify`, and a look on a stand-in Keystone in light and dark, at desktop and phone widths.
