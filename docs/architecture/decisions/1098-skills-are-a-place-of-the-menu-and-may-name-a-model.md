# 1098. Skills are a place of the menu, and a skill may name the model its work is done on

December 22, 2026 · agents and interface lanes, P26-01 and P26-02

## The question

The owner asked for skills and hooks to come out of Settings to the top level, to be searchable, and for a preferred model that falls back to the next one when it is not available or not working. Where do they go, what is the model fixed to, and what is "the next one"?

## The decision

- **One row, Skills, in the side menu,** with Skills and Hooks as its two halves and one search over both. Two rows would crowd a menu the owner has already had thinned. The old addresses under Settings go to it, and Settings keeps a link. It is a view like the others, so it can be hidden, moved, or left out of a set.
- **The search reads everything:** names, when a skill is used, its instructions and model; a hook's tool, words and note.
- **The model is the skill's.** A skill is where "this kind of work is best done by that model" belongs. A chat has its picker, and a scheduled task its own model already. A hook calls no model.
- **It takes over from the step after the skill is loaded, for the rest of that reply.** The chat's own model reads the message and finds the skill. The next message is the chat's again.
- **The next one is the turn's own route:** the chat's model, then the person's fallback chain. Any failure before the reply begins moves on, a refused request too. In a chat a refused request ends the turn, as another model would likely refuse it as well; here the model may simply be wrong for the work, and one that was working is there to go back to.
- **It is held to what holds a pick in a chat:** the admin's allowed models, the monthly cap, and fixed rule 3. A chat that holds sensitive content stays on local and trusted models, whatever its skills name.
- **Only the person sets it.** The agent cannot move its own work to a dearer model by writing a skill.

## Why not another way

- **The skill's model at the head of the fallback chain.** Each call is built for the least of its route, so the smaller of the two models would shrink the context of the other. A second try builds the step again for the model that takes it.
- **Choosing the model before the turn starts.** It would need a guess at which skill the message is about. The model already makes that choice when it loads one.
