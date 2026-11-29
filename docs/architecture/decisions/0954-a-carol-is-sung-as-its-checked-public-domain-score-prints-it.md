# 0954. A carol is sung as its checked public-domain score prints it, even where that differs from how it is sung now

November 29, 2026 · decided in the P10-12 follow-up

## The question

The owner said yes to Deck the Halls, Up on the Housetop and Jolly Old Saint Nicholas, each once its tune was checked against a public-domain score, and asked for Jingle Bells to be checked too. The oldest printings found do not always match the versions most people know. Which version goes in?

## The decision

- **Each song is sung as the public-domain score it was checked against prints it**, words and tune from the same printing, and the song's `checked` field names that score and its year. Nothing is filled in from memory where the score says otherwise.
- **Deck the Halls** is Thomas Oliphant's 1862 words on John Thomas's 1862 setting of Nos Galan, from the book where the words first appeared. That printing differs a little from today's tune: "boughs of" is on one note, it has the third "Fa la" line that later printings left out, and the last "Fa la" climbs before it falls. The words are the 1862 ones ("Fill the meadcup, drain the barrel").
- **Up on the Housetop** is Hanby's own first verse and chorus as printed in The Forest Choir (1867), under his title "Santa Claus". The words now usual ("reindeer pause", "ho, ho, ho") are a later reworking whose author and date could not be traced, so they are not used.
- **Jolly Old Saint Nicholas** is the first verse and James R. Murray's tune as printed in 1874 and 1881, which match each other and today's tune.
- **Jingle Bells keeps the tune sung today.** Pierpont's 1857 print has a different refrain, but the refrain sung now is the one people know as Jingle Bells, and it is in public-domain prints too: Henry S. Sawyer's 1911 arrangement, which matches every pitch in the song, and a public-domain engraving on Wikimedia Commons. So the check is against a print of that form, not the 1857 one.

## Why

- The rule is public domain in words and tune, checked against a score. Words and tune from one dated printing make that rule easy to show and to check again.
- The older Deck the Halls and Up on the Housetop are close enough to be recognised, and a later version whose source cannot be dated is the thing the rule exists to keep out.
- Jingle Bells is different because its modern form has a dated public-domain print of its own, and the 1857 refrain would not sound like Jingle Bells to anyone.

## What it costs

- Deck the Halls and Up on the Housetop will sound a little old-fashioned to someone who knows only today's versions. If the owner wants today's versions, each needs a public-domain print of that form (before 1931) to check against, and then only the data changes.
- Two small differences between the Jingle Bells scores (the high D after the first "open sleigh", and the second note of "open") were left as the song had them. The spec says which.
