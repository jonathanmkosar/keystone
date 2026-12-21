# 1067. A spoken message is sent by the composer's own send after a pause, and an approval card is never answered by voice

December 20, 2026 · decided in P10-02

## The question

Dictation never sends (decision 0502). Voice mode has to, or it is not a conversation. Who sends, when, and what can a voice never do?

## The decision

- **What was heard goes into the box, as it does with dictation**, at the end of what is there, phrase by phrase, with the words still being heard shown apart. The person sees what will be sent before it is.
- **A pause sends it.** When no new word, final or not, has come for `voice.mode_pause` (1.8s), the machine asks the composer to send. It is given no other way: the composer's `send()`, the one Enter and the send button call, sends the box through `onSend`, once, as it sends a typed message. Some browsers make nothing final until they are stopped, so the pause counts every word and the words not yet final go in the box as they stand.
- **Nothing is sent over a turn.** While a reply is under way the composer cannot send, so words heard then wait in the box and are sent when the turn ends.
- **The person keeps the controls.** The round control pauses listening, and a pause sends nothing by itself. Typing in the box pauses it too. The composer's own Send sends at once. Leaving voice mode leaves the words in the box.
- **A card is never answered by voice.** The machine is given no way to answer an approval and its files name none; the `voice mode` check refuses them if they ever do. While a card waits voice mode does not listen at all, so nothing said beside a card can be taken for an answer or sent as a message; it says once, aloud, that Keystone needs an answer on the screen, and the panel says voice mode never answers a card. Pressing the microphone while a card waits still does not listen. When the person has answered on the card, the reply goes on being spoken.
- **Silence closes the microphone.** After `voice.mode_idle` (2m) with no word heard, voice mode pauses. A page put away stops listening.
- **Where it is offered.** In the new chat and in a chat. It goes with the new chat's first message to that chat's own address, and going anywhere else leaves it. Not on a project's page yet.

## Why

- One send path keeps every rule the composer already has: nothing during a reply, the files and the location that go with a message, the model picked, and the record of the turn.
- Fixed rule 2: a side effect happens only under the approval policy. A voice in a room is not the person's answer: it can be anyone's, or the reply's own echo.
- A microphone that stays open is a thing to avoid by default.

## What it costs

- A person who pauses to think for longer than the pause sends half a thought. The setting is theirs to lengthen.
- Hands-free ends at a card: the person has to look and press.
