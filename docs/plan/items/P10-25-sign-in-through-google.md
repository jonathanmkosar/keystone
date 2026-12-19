# P10-25. Signing in through Google

Status: provisional: Google refuses the agent's browser; the route is untried with another service
Lane: agents
Depends on: P10-10, P10-22
Owner gate: None to build. His try: ask the agent to sign in to a site using Google.
Built without the gate: Everything.
Scope: The owner's chat of December 19, 2026, "Sign into Tavily using Google": the browser refused `accounts.google.com`, and the agent offered him things to do himself. His words: "We should be able to just use our email and sign in if we're already signed into the browser session into Google", and "We should just automatically add it to the approve sites".
Proof: `go test ./internal/tools/browser -run 'TestASignInPageSaysHowTheAgentSignsIn|TestTheSignInServicesOpenAsShippedAndThePaymentSitesDoNot|TestASignInThatLeadsBackToAnotherSiteIsDone'`; `go test ./internal/tools/browser/guard -run TestMainDomainIsTheSiteAHostBelongsTo`.

## Built, December 19, 2026 (agents 041, decision 1044)

- The sign-in pages of Google, Microsoft and Apple are off the shipped block list.
- A page that asks for a sign-in, and a refused typing or click on one, say to call `browser_sign_in` with the site.
- A sign-in that leads on to another site's page is done, and the service is listed.
- The agent is told the route, in `agents.browser_sign_in_text` and at the end of every sign-in's result.

`docs/architecture/browser-use.md`, "Signing in through Google", has the flow.

## Not proven

That Google lets the agent's browser sign in. Only his try can show it.

## Not built

- The first site is not listed after a sign-in through a service, so its sign-in lasts as long as the browser does.
- Nothing takes a sign-in from his own browser.

## The owner's try, December 19, 2026

Google's page opened and then answered "Couldn't sign you in. This browser or app may not be secure." Google does not sign in a browser that a program drives. Keystone does not get round that (decision 1047); P10-28 makes it say so and take the site's own sign-in. The route built here stands for a service that does not refuse the browser.
