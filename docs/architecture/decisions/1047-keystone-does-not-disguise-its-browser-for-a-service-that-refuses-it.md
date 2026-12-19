# 1047. Keystone does not disguise its browser for a service that refuses it, and says so with the next step

December 19, 2026 · decided in P10-28

## The question

The owner tried signing in through Google in the agent's browser. Google's page: "Couldn't sign you in. This browser or app may not be secure." Google does not sign in a browser that a program drives. Decision 1044 opened Google's sign-in page and said this was not proven either way. It is now. What does Keystone do?

## The decision

**Keystone does not get round it.** Its browser is not dressed as one a person drives: no hiding that it is controlled, no borrowed identity, no patched page scripts.

**It says so, once, with what to do.** A page that carries the refusal ends `browser_sign_in` with an error and no card, and `browser_read` of such a page ends with the same words (`RefusesBrowser`): the service refuses a browser a program drives; do not try again; do not send the person to the sign-in view, which is the same browser; go back to the first site and sign in with its own email and password; if it has none, ask the person for what the errand needs.

**The agent is told ahead of time** in `agents.browser_sign_in_text`: with Google, use the site's own sign-in.

## Why

- The refusal is the service's own rule about who may sign in, made to protect its accounts. Getting past it means making the browser lie about what it is. That is not a thing Keystone does for anyone, and a public repository is not the place to keep the means.
- It would also be a moving target that breaks without warning, with the person's Google account the thing that gets flagged.
- What he needed was the errand done. Most sites that offer Continue with Google also take an email and a password, and since P10-27 the agent signs in with those from the chat.
- A card or the sign-in view could not help: they lead to the same browser and the same page. Saying so stops the loop he was in.

## What it costs

- **A site that signs in only through Google cannot be signed in to by the agent.** The person does that part themselves, elsewhere, and gives the agent what the errand needs.
- **An account made with Google has no password at the site** until the person sets one there.
- **The words are Google's.** Another service's refusal reads differently and falls to the check card until its words are added to `refusedWords`.

## What was not chosen

- **Hiding the automation.** See above.
- **Leaving the page to the check card.** It asked the person to finish in the sign-in view, where the same refusal waits.
- **Putting Google's sign-in page back on the block list.** The agent then learns nothing but "blocked", and other uses of the page go with it.
