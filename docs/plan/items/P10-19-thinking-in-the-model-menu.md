# P10-19. Thinking in the model menu

Status: provisional: waits on the owner's look, on a computer and on his phone
Lane: interface
Depends on: P10-17
Owner gate: None. The owner picked this reading on November 30, 2026; his look at the built menu.
Built without the gate: Everything.
Scope: The owner's ask of November 30, 2026, "For thinking like menu, we should add model Menu as well", and his pick among three readings: "Thinking in model menu". One chip: the model menu lists the models on top and the thinking levels below, as the Claude app does, on a computer and in the phone's model sheet. The separate Thinking chip and the + sheet's Thinking row go. The model chip names a picked level.
Proof: The web build and tests; verify green; the menu seen in the browser pane on the released server.

See `docs/plan/PLAN.md` for the intent and `docs/plan/PARALLEL.md` for lanes and gates. There is no mockup: it is built from the tokens and the model menu's classes, and is provisional.

## Plan

Built on `reboot` by the integrator, from 99b66b9. Decision 0996, journal `docs/journal/2026-11-30-interface-022.md`.

1. `ThinkingPicker.tsx`: the chip's state and calls become a hook, `useThinking`, and its menu a part, `ThinkingSection`; `applyNewChatThinking` stays.
2. `ModelPicker.tsx`: calls `useThinking`, draws `ThinkingSection` under the models and their notes, names a picked level on the chip, reads the chat's level again as the menu opens.
3. `Chat.tsx`: the Thinking control leaves both composers' `beside`, and with it the + sheet's row.
4. `thinking.css`: the old chip's rules go; the part's rule and heading and the chip's level are added.
5. Docs: `web.md`, decision 0996, the journal, `STATE.md`.

## Result

Built, November 30, 2026. Journal `docs/journal/2026-11-30-interface-022.md`, decision 0996, "Thinking levels" in `docs/architecture/web.md`.

- The model menu: Auto and the models, their notes, then a rule, a "Thinking" heading with a light bulb, Auto and the model's levels, the thinking line, and Models and keys. A model with no levels shows no part. Arrow keys move through both parts.
- The chip: the model's name, then a light bulb and the level once one other than Auto is picked; on a phone the light bulb alone. Its accessible name says both.
- A level keeps the menu open; a model closes it. The server is unchanged.
- Proof: `npm run build` (type-checked) and `npm test` (263); `web/dist` rebuilt; `go run ./tools/verify` green; the menu seen in the browser pane on the released 9080 server.
- Provisional: the owner's look, on a computer and on his phone.
