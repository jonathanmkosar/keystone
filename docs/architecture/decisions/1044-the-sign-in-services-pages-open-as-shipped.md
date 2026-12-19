# 1044. The sign-in services' pages open as shipped

December 19, 2026 · decided in P10-25 · changes the shipped list of [0581](0581-every-request-is-decided-and-a-page-sends-only-on-an-approved-click.md)

## The question

The agent's browser shipped refusing the sign-in pages of Google, Microsoft and Apple, with PayPal and Stripe's checkout. A person who had listed one of them in Signed-in sites had it opened for them alone. The owner asked his agent to sign in to a site using Google, was refused by that list, and said: "We should just automatically add it to the approve sites." Should the list still hold them?

## The decision

**No. As shipped the list holds the two payment sites only.** `agents.browser_blocked_hosts` is still a setting, and an install adds any host back.

**The agent signs in to the service with `browser_sign_in`,** as to any site: the person's answer on the sign-in card, Keystone's typing, the site listed when it is done.

**A page that asks for a sign-in tells the agent to do that,** on any site, and no longer says that the browser never signs in.

## Why

- The list was written when the browser never signed in (decision 0581, P10-03). Since P10-10 it does, on the person's own answer, and the model never holds a password. What the list still did for these hosts was stop a sign-in the person asked for.
- Opening a sign-in page gives a page nothing. The protections that matter are elsewhere and unchanged: `browser_type` refuses every password, code and sign-in field; a password is typed only by Keystone, only on the site it was given for; every click on a signed-in site asks, or runs under the person's own leave.
- He decided it, in words, about his own install and about what Keystone ships.

## What it costs

- **A planted page can send the browser to a real sign-in page.** It could before, to every other site's. Nothing is typed there without the person's card.
- **Once he is signed in to Google in the agent's browser, a page can try to walk the agent through "Continue with Google" on a site he never asked for.** Each click on Google's pages asks him, unless a leave he gave names `google.com`. That is the reason to name it on a task's card only for a task that needs it.
- **An install that relied on the old list** has the three services open after this release unless it had set the list itself.

## What was not chosen

- **Listing `google.com` for the person the moment a page leads there.** It would open the host for one person, as now, and do nothing a shorter list does not, while writing to their sites without an answer from them.
- **Keystone clicking the service's button itself.** The agent's own click works, and was what happened in his chat; the refusal came after it.
- **Taking his Google sign-in from his own browser's profile.** It would read another program's kept cookies, behind his keychain. Not without his asking for it.
