# P10-27. The agent signs in with what the person wrote in the chat

Status: provisional: waits on the owner's try in his own chat
Lane: agents
Depends on: P10-10, P10-23, P10-25
Owner gate: None to build. His try: an errand that signs in with an email and a password he gives in the chat.
Built without the gate: Everything.
Scope: The owner's asks of December 19, 2026. At a sign-in page his agent did not put in the email: "Agent should put the password in. Agent should put the email in." Then: "I'm willing to save a password ... but I need the streamlined experience, not a approval card never ending."
Proof: `go test ./internal/tools/browser -run 'TestTheAgentSignsInWithWhatThePersonWroteInTheChat|TestAPasswordThePersonDidNotGiveForThisSiteIsNotTyped|TestAGivenPasswordTheSiteRefusesBringsTheCard'`.

## Built, December 19, 2026 (agents 044, decision 1046)

- `browser_sign_in` takes `username` and `password`. Keystone types them when the chat's model is local or trusted and the person themselves wrote that password and the site's name in the chat. Otherwise the card asks.
- A sign-in made this way is saved in the vault once the site has taken it.
- The agent is told in `agents.browser_sign_in_text`, in the tool's own words and on every page that asks for a sign-in.

`docs/architecture/browser-use.md`, "Signing in with what the person wrote".

## Not built

- **Fewer cards on a signed-in site.** A person's switch that let a plain click or typing there run without a card was built and taken out the same day: `verify`'s approval and browser use checks, which stand on fixed rule 2, hold that a form sent on a signed-in site waits for the person under every policy (decision 0853), and no check on a fixed rule is loosened. The question is in `STATE.md`. `allow_task` (P10-23) is the one card that covers an errand today.

- A site's code or check still comes to the person on a card: only they have the code.
- Nothing masks the password in the tool call's record. It is in the chat because the person wrote it there.
- A site that refuses an automated browser is not got round.
