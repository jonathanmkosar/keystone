# P10-28. A service that refuses the agent's browser is said so, with the next step

Status: provisional: waits on the owner's try in his own chat
Lane: agents
Depends on: P10-25, P10-27
Owner gate: None to build. His try: the errand again, with the site's own email and password.
Built without the gate: Everything.
Scope: The owner's screen of December 19, 2026: in the agent's browser Google answered "Couldn't sign you in. This browser or app may not be secure."
Proof: `go test ./internal/tools/browser -run TestAServiceThatRefusesTheBrowserIsSaidSoAndNoCardIsRaised`.

## Built, December 19, 2026 (agents 045, decision 1047)

- `browser_sign_in` on such a page ends with an error that says what happened and what the agent does next. No card is raised.
- `browser_read` of such a page ends with the same words.
- `agents.browser_sign_in_text` tells the agent to use a site's own sign-in where it offers Continue with Google.

`docs/architecture/browser-use.md`, "Signing in through Google".

## Not built

- Nothing disguises the browser. Decision 1047.
- Only Google's words are known. Another service's refusal goes to the check card.
- Bringing a site's sign-in over from the person's own browser. It would need his asking.
