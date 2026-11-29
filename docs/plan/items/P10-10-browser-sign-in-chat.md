# P10-10. Signing in from the chat

Status: todo
Lane: agents + interface
Depends on: P10-09, P2-03
Owner gate: The live check with the owner's Yahoo account, signing in through the card; the agent mockups (P1-05), for the cards only.
Built without the gate: Everything, proven on stand-in sites on this machine; the cards from the tokens, provisional.
Scope: The `browser_sign_in` tool; the sign-in card and the code card in the chat, with their stream events and routes; the person's saved username and password for a site in their vault; Keystone typing them only on a page under that site, over https, into the fields the guard reads as username and password, page by page; the card that opens P10-09's sign-in view for a bot check; Sign in by itself or Ask first for each site; Change password and Remove password in Signed-in sites; `agents.browser_signin_steps` and `agents.browser_signin_wait`. Changes P10-09 in one way: Keystone may type a saved password; a decision record says what of 0850 to 0855 still holds.
Proof: Every line of the spec's proof.

See `docs/plan/SPEC-browser-sign-in-chat.md` for the design this item delivers, `docs/plan/SPEC-browser-sign-in.md` for what it builds on, `docs/plan/PLAN.md` for the intent, and `docs/plan/PARALLEL.md` for lanes and gates.
