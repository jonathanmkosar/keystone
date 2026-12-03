# 1005. A reply has one work box, with the model line inside it

December 2, 2026 · decided in the interface lane, on the owner's asks from his phone that day

## The question

The owner sent a picture of a weather chat on his phone. The reply had two closed boxes, "Thought for 1 second" and then a tool's line, with one short sentence between them; under the answer sat two lines about Auto, the model and step and then the tier, effort and decision score. He asked for one box holding everything from both, and for the decision lines to go with the thinking and the turn inspector instead of under the answer. He also said the chat sometimes locks and cannot be scrolled, while scrolling down or on coming back to the browser, and asked for weather in Fahrenheit by default.

## The decision

1. **One work box a reply.** Every thinking block and tool call of a reply is gathered into one box, drawn where the first of them is (`gatherWork` in `web/app/src/workBox.ts`). A line the model said between two steps goes into the box in its place among them when it is one paragraph of at most `interface.work_box_said_chars` characters, 280 as shipped. Longer text between steps is part of the answer: it stays under the box, and the steps after it are still listed in the one box.
2. **The model line is the box's last line.** On Auto, which model wrote the reply, at what effort and step, and the reason, are the last line inside the open box (`RouteLine`). Nothing about Auto is under the answer, with one exception: the notice that the local machine was not answering and another model wrote the reply (`RouteNotice`) stays under the answer, because a person should see that without opening anything. The turn inspector shows the verdict as before.
3. **The page does not scroll, only its lists.** Inside the frame, `html` and `body` take no scroll and no overscroll, and the side menu, the content and the chat keep a swipe that reaches their end to themselves (`overscroll-behavior`). The chat also stops following the newest words while a finger is on it, and does not start again until the finger is lifted (`held` in `src/Chat.tsx`).
4. **Weather is imperial by default.** `weather.units` ships as `imperial`; a person who wants metric sets it. A value that reads as neither is taken as imperial.

## Why

- **One box is what was asked for, and what the box was for.** The box of November 28, 2026 hid the work between two stretches of text. A model that says "Let me check the weather" between thinking and a tool call made two boxes of one piece of work. The sentence is part of the work, so it goes in with it.
- **A length, not a guess at meaning.** Keystone cannot tell a remark from an answer by reading it. One short paragraph between two steps is a remark nearly every time; several paragraphs or a long one are something the person should read. The length is a setting because it is a judgement someone may want to move, and 0 puts every line back under the box.
- **The model line answers "why did it do that", the same question the thinking answers.** Under every answer it was noise on a phone. The notice stays out because it reports something wrong, not something routine.
- **The lock.** On an iPhone a swipe that reaches the end of a list is handed to the page; the page stretches, and the list does not move until the page settles. That reads as a locked screen. The second cause was Keystone's own: a reply still arriving pulled the chat to its end while the person's finger was moving it.
- **Fahrenheit** because the owner asked, and the install's people are in the United States. It stays one setting a person changes.

## What it costs

- A model that says something short and important between two steps has it folded into the box. The answer after the last step is never folded, so what the model ends on is always shown.
- The model's name on Auto is one tap further away. The picker's footnote under the composer still says a reply is routed afresh and where the detail is.
- The scroll fix is not proved on an iPhone from this machine: no check here drives Safari's touch scrolling. It is provisional until the owner has used it on his phone.
- A person who had never set `weather.units` gets imperial from this release on.

## What would change it

The owner's look at the box on his phone; a report that the chat still locks, which would point at the keyboard and the viewport height instead; a model whose short lines between steps are the answer.
