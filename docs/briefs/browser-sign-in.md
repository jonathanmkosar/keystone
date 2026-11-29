# Brief: sites the agent's browser is signed in to

The owner's ask, November 28, 2026: "I want to be able sign in. For example I need yahoo fantasy football updates from my league need to make updates to roster."

Asked whether Keystone should reach Yahoo Fantasy through Yahoo's API (an OAuth connector) or through a signed-in browser, he chose **the signed-in browser**: the agent's browser may keep a sign-in that the person makes themselves, for sites the person lists.

**Later the same day**, after trying the sign-in view: "I would like the agent to handle the user and password sign-in. No bad experience. I need a more streamlined experience. I want the experience in the agent chat." Asked how to give the password, he chose a card in the chat over typing it in a message. That is P10-10 (`docs/plan/SPEC-browser-sign-in-chat.md`): the agent asks with a card, Keystone saves the password in his vault and types it into the site itself, and the model never sees it. The sign-in view stays for bot checks. The first build of the view also took keys only on the screenshot, which a phone cannot type into; a typing box under it was added the same day.

## What this changes

`PLAN.md` said the agent's browser "holds none of the person's sign-ins", and phase 10's exit was that browser use "never touches his own sign-ins". That was the plan's intent, not one of the four fixed rules. It becomes: the agent's browser holds a sign-in only for a site the person listed and signed in to themselves, and acts on it only under the approval policy. The four fixed rules are unchanged; rule 2 (a side effect only under the approval policy, never approved by content the agent read) is what keeps a signed-in browser safe.

## What stays as it is

- The agent never types a password, a one-time code or a payment detail, and never solves a CAPTCHA or other bot check. The person does those, in the sign-in view.
- Every page is outside content. Every click and every typing on a signed-in site asks first, under every policy.
- The browser still never opens the shipped sign-in and payment hosts unless the person lists one, and still refuses a cookie for a site that is not listed.
- The person's own browsers and their profiles are never read.

## Questions, with the recommended answers (assumed until the owner says otherwise)

1. **How does the person sign in?** In a live view of the agent's browser inside Keystone: a screenshot that refreshes, where the person's own clicks and keys go to the page. It works from the phone and from another room, which a window on the server's screen would not. Recommended: the live view.
2. **Which sites?** Only those the person adds, by their main domain (for example `yahoo.com`), which covers every name under it. Recommended: as stated.
3. **May a scheduled run or a background task use a signed-in site?** Yes for reading. A click or typing waits for the person's approval, as it does anywhere. Recommended: yes, with `agents.browser_sites_unattended` on.
4. **How long is a sign-in kept?** Until the person forgets the site, or the site itself ends the sign-in. Recommended: as stated.
5. **Is a signed-in site's page sensitive?** Not by default. The person may mark a site sensitive, which holds any chat that reads it to local or trusted models, as a sensitive space does. Recommended: off by default, a switch for each site.
