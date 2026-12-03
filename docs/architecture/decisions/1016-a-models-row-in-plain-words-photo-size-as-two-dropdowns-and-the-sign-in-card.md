# 1016. A model's row in plain words, photo size as two dropdowns, and the sign-in card

December 3, 2026 · decided in the interface lane, from the owner's canvas

## The question

The owner's canvas of December 2026 has two boards the app did not match. "Settings: models and photo size in words" draws a model as a plain name, a small tag for where it runs and one sentence, with the registry's facts behind Details, and photo size as one card with two dropdowns. The app showed a model as its label, its registry name in the mono face, "adapter · provider model · N tokens" and two pills, and photo size as two groups of five radio rows. "Keystone's own sign-in" draws a large arch standing on a card with a double copper rule along its top, round avatars with one initial, "Password for Dana" and one quiet theme button under the card. The app had the small mark inside a plain card, square avatars with two letters, the whole name in the label and a three-way switch inside the card.

The brief that asked for the work added three things the boards do not draw: a sentence on what a hosted model costs ("Hosted. Costs about $3 for a million words in."), a dropdown for the quality next to the one for the size, and the double copper rule under the wordmark in the middle copper, `border-bottom: 3px double var(--c2)`. It also named a bug: the sign-in page split a name into words with `/s+/` where `/s+/` was meant, so a two-word name gave the letters of one word.

Building them raised four questions the boards do not answer.

1. The board gives each model a sentence of its own ("Quick, for everyday questions."). The registry holds no such sentence. What does a row say?
2. The board tags the local model and no other. Does a model away from home get a tag?
3. The board's theme button says "Dark theme" on a light page: a switch between two. The app has three choices. How does one button reach three?
4. The arch on the sign-in page is the arch behind the new chat screen's greeting, which `chat.css` places and fades. How does the sign-in page use it without changing the home screen?

## The decision

**Built to the boards, and where a board says more than the app knows, the app says what is true.**

- **A model's sentence is about where it runs, by its class, and only a local model is said to keep what it is sent at home.** `web/app/src/modelWords.ts`. Local: "Runs at home. Nothing you send it leaves the house.", the board's words. Hosted: "Someone else runs it. What you send it leaves the house, and nothing from a sensitive space is ever sent to it." Trusted: "Someone else runs it, and it is marked trusted. What you send it leaves the house, content from sensitive spaces included." A class the registry does not have is said to leave the house. A second sentence says what it costs, from the registry's price in dollars for a million tokens: "Costs about $3 for a million tokens in, $15 for a million out.", or "No cost is counted for it."
- **Every model has a tag.** Local in the "ok" green, Cloud and Cloud, trusted in grey.
- **A key that is not stored is said on the row**, not only inside Details.
- **Details is closed at first** and holds the registry name as "Name in setup files", the adapter, the provider's model, the endpoint as "Address", the context size, the output limit as "Longest reply", the whole price with any cache prices, the thinking levels a person may pick, and the key's state. Edit and Remove stay on the row.
- **Photo size is one card with two rows**, "For the model at home" and "For cloud models", each a real `select` reading like "Medium, 1,024 px", with the chosen size's token estimate on a quiet line under it and the default named when another is chosen. A third row, "Quality of a shrunken photo", is a dropdown for `uploads.image_quality`: Low 60, Medium 75, High 85 (the default) and Highest 95. The settings' keys and values are unchanged.
- **The theme button says the theme that is on and goes through the three**: "Theme: Dark", then Light, then System, each press wearing the next, with "Press for Light." in its longer name.
- **`Arch` is not changed.** The sign-in page wraps it in an element of its own, and its stylesheet undoes the home screen's place and fade for an arch inside that element.
- **The rule is under the wordmark, in the middle copper**, `border-bottom: 3px double var(--c2)`, as the brief asked and as under the side menu's wordmark. The card's top is its plain line. The avatar is the keystone's colour, `--key`, with the letters in `--page`.
- **Initials, split on white space.** `initials` in `signInPage.ts` splits on `/\s+/`: the first letters of the first and last words, "DE" for "Dana Example", or the first two letters of a one-word name, as the page did before.

## Why

- **The sentence is a promise about private content.** "Nothing you send it leaves the house" is the reason a person picks the model at home. The registry makes it true for a local entry: its endpoint must be this machine or the home network, or the entry is refused. It is false for every other class, so no other class may say it, and the test reads the classes from `internal/models/models.go` so a new one cannot arrive without a sentence.
- **What a model is good for is not something Keystone knows.** A sentence such as "Quick, for everyday questions" would be invented for each model, or typed by the person in a field the registry does not have. Where it runs is known for every model.
- **A tag on one model only leaves the others to be guessed.** A person reading down the list should not have to work out that no tag means the cloud.
- **A model with no key cannot answer.** With the key's state behind Details, a row would look ready when it is not.
- **A real `select`.** A phone opens its own wheel for it and a keyboard moves through it with no code of Keystone's. A drawn listbox would need both built and tested.
- **The cost stays in sight.** The photo size setting exists because a full phone photo cost the owner's local model about 12,000 tokens a turn. A dropdown that showed sizes with no cost would hide why the choice matters.
- **A button named for the next theme cannot say which is on.** With two themes "Dark theme" on a light page is clear. With three, a person on System, whose page may be light or dark, would read "Light theme" and not know where they are. The theme that is on, and a press to change it, is plain.
- **The brief over the board for the rule and the initials.** The board draws the rule along the card's top in the outer copper, `--c3`, and one initial in each round. The brief asked for the rule under the wordmark in `--c2` and for initials, and named the split as the bug, so the brief is built and the board's way is written here for the owner to choose.
- **The price is a known fact.** Unlike what a model is good for, its price is in the registry, so the row can say it in plain words. It says tokens, not words, because that is what the price is for.
- **The quality in the same card.** The brief asked for a dropdown for the size and one for the quality. The board has two size rows, by where the model runs, and the setting by class is what P9-06 built, so both size rows stay and the quality is a third.
- **The keystone's colour for the avatar.** It is the board's dark stone on the light page. On the dark page it is ivory with a dark letter: the pair turns over with the theme, and both are easy to read.
- **A sign-in class of its own.** The square avatar's rules in `styles.css` were drawn by the sign-in page alone, so they are removed and the page's rules are in `signin-page.css`. The setup page, the Access page and the admin's sign-in use `.center-card`, which is not touched.

## What it costs

- A person no longer sees a model's registry name, adapter and window without opening Details.
- A hosted model's sentence is longer than the board's, and is the same for every hosted model.
- The photo size screen no longer shows all five costs side by side: a person sees a size's cost by choosing it. The "Default" mark on a row is now a few words under the dropdown, shown only when another size is chosen.
- The theme button's words are not the board's, and the rule's place and colour and the one initial differ from the board too.
- The quality is now in two places, this card and General.
- On the sign-in page the theme takes up to two presses to reach, where the switch took one.
- The setup page, the Access page and the admin's sign-in do not have the arch or the new card. The board is of Keystone's own sign-in only.
- The model and photo size screens keep their headings above the card, as every settings page has them, where the board draws the heading inside the card.
- Nothing here was seen in a browser when it was built: the wide and phone layouts, both themes and the arch on the card are untested by eye.

## What would change it

A field in the registry for what a model is good for: then the row can say it, after the sentence on where it runs. The owner's word that the theme button should read as the board has it, or that the rule and the round should be as the board draws them: along the card's top in the outer copper, with one initial. A board for the setup page or the admin's sign-in.
