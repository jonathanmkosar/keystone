# 0996. Thinking is the lower part of the model menu, not a chip of its own

November 30, 2026 · decided in P10-19

## The question

P10-17 put the thinking levels in a chip of their own, beside the model picker on a computer and a "Thinking" row of the phone's + sheet. The owner asked for the model menu to work like the thinking menu, and when given three readings picked "Thinking in model menu": one chip, the models on top and the thinking levels below, as the Claude app draws it. Where do the levels go, what does the chip say, and what happens to the old chip and the + sheet row?

## The decision

- **One menu.** The model menu lists Auto and the models, its notes, then a rule and a "Thinking" heading with Auto and exactly the levels the shown model takes, then the link to Models and keys. On a phone the same menu is the model sheet. A model with no levels shows no thinking part.
- **The old chip and the + sheet row go.** Two ways to the same choice would be one too many; the + sheet keeps the things that are not about the model.
- **The chip names the level** once one other than Auto is picked: a light bulb and the level after the model's name on a computer, the light bulb alone on a phone, where the row has no room. Auto adds nothing, so a person who never picks a level sees the chip as before.
- **Picking a level keeps the menu open**, so the check is seen to move and a model can be picked after it; picking a model closes it, as before.
- **The state and the rules stay where they were.** `ThinkingPicker.tsx` keeps the chat's choice, the new chat's pick and the calls, now as a hook (`useThinking`) and a part (`ThinkingSection`) the model picker draws; `thinkingWords.ts` is unchanged, and so is the server.

## Why not the others

- **A description under each model** was the second reading. It is still open, and fits the same menu later.
- **A Model row in the + sheet** would have made a second way to the model on a phone, the problem this removes for thinking.

## What it costs

The model menu is taller for a model with levels: four or five more rows. On a phone the sheet scrolls, as it already does with many models.
