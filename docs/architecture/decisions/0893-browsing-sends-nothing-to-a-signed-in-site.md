# 0893. Browsing sends nothing to a signed-in site

November 29, 2026 · decided in P10-11

## The question

While an approved click is under way the page may send (decision 0581): a form, a script's post. A browsing call is not approved by anyone. If it sends as an approved one does, a link's script on a signed-in site, or a search button on another site whose form posts to the signed-in site with the person's cookies, could change the person's account with no card.

## The decision

**While a browsing call acts, the browser's request policy refuses any request that sends (any method but GET, HEAD and OPTIONS) to one of the person's listed sites** (`guard.Request.Keep`, `guard.ErrBrowseSends`), whatever page the tab is on. Sending elsewhere is allowed as during an approved click, so a search form or a page's own search posts still work off a signed-in site. The person's flag is `person.browsing`, set around the click or the typing and read by the policy outside the person's lock; a browser started without the person's sign-ins keeps no sites.

## Why

- On a signed-in site the spec lets only what cannot change the person's account browse. Structure (decision 0891) picks links, tabs and searches; this makes "cannot change" hold even when a page's script does more than its structure says, and closes the way in from another site's form.
- Modern searches often post in the background; refusing every send while browsing would break the owner's flight search.

## What it costs

- A signed-in site whose search posts in the background gets no results from a typing that browses; the search's button there asks anyway (decision 0891).
- A site that changes the person's account on a GET is not stopped. That is the site's fault and rare; its buttons and forms still ask.
