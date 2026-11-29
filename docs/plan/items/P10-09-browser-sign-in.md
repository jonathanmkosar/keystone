# P10-09. Sites the agent's browser is signed in to

Status: todo
Lane: agents + interface
Depends on: P10-03, P15-06
Owner gate: The live check with the owner's Yahoo account, which he signs in to himself; the agent mockups (P1-05), for the screens only.
Built without the gate: Everything, proven on a stand-in site on this machine; the screens from the tokens, provisional.
Scope: The person's signed-in sites in their database; Settings → General → Browser use → Signed-in sites; the sign-in view (a refreshing screenshot of the agent's browser taking the person's own clicks and keys, never the model's); the listed sites' cookies kept sealed in the person's folder and set at the browser's start; every click and typing on a signed-in site asking under every policy; sensitive sites; `agents.browser_signin_idle` and `agents.browser_sites_unattended`. Changes P10-03: a decision record says which parts of 0580 to 0585 still hold. `PLAN.md`'s line on browser use and phase 10's exit change with it.
Proof: Every line of the spec's proof.

See `docs/plan/SPEC-browser-sign-in.md` for the design this item delivers, `docs/briefs/browser-sign-in.md` for the owner's ask and the assumed answers, `docs/plan/PLAN.md` for the intent, and `docs/plan/PARALLEL.md` for lanes and gates.
