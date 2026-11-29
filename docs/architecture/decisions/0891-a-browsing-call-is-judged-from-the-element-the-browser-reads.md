# 0891. A browsing call is judged from the element as the browser reads it, and the card says why in plain words

November 29, 2026 · decided in P10-11

## The question

Which clicks and typings only browse, who decides, and what does the card say for one that asks?

## The decision

**`guard.Judge` decides, from plain values only**: the element as the browser describes it at that moment (its kind; its own words: text, label, value and title; its link as the page wrote it; its menu mark; its form, the form's method and the form's other fields, without their values), the text a typing would type, the signed-in site the page is on, the install's ask words and the person's name. It lives in the guard, which imports nothing of Keystone's and is a guard of fixed rule 2, so it can read no setting: the words and the name come in as values.

**In this order**: a click whose own words hold an ask word (`agents.browser_ask_words`, whole words with plain endings: books, booking, payment) asks; typing personal data, or into a field that asks for it, asks, and so does a click that sends a form holding such a field; on a signed-in site anything but a plain link, a tab or a menu that sends no form, or typing into a search field, asks; everything else browses.

**The describe script reads it**: `ksDescribe` in `chromium.go` adds the element's text, value, title, written link, menu mark, form method and the form's other fields (kind and words, at most 40, no values, no hidden fields). The fake carries the same fields.

**The card's reason is the call's**: a browser call that asks after outside content or on a signed-in site says "This books something.", "This types your email address.", "This sends a form that asks for your email address.", "This changes your account on harbour.example, where the agent is signed in as you." (`browser.WhyAsks`), in place of "Asking because this chat read outside content, from browser_open.". The reason code (`outside`, `signed_in`) is unchanged; a policy's card keeps its sentence.

**The person's name** is the name their profile in the install holds (`tenant.Tenant.Name`); typing it whole, or its first or last word of four letters or more, asks.

## Why

- The model's input names an element and a text; it cannot say what the element is. The page's text can say anything about itself, and a button labeled "Search" can buy. The element's structure and own words, read by the browser, are what a person would look at.
- Words alone cannot be trusted where the agent acts as the person, so on a signed-in site the structure decides; off one, the browser acts as nobody, so words and personal data are enough.
- A date is not personal data, so a date picker browses; a date of birth is told by its field.
- The person reads what the call does, which is what they need to answer; why Keystone asked is the reason code, kept for the record.

## What it costs

- A word list is blunt: "Apply" in a date picker, "Cancel" on a dialog and "Drop-off" on a car rental ask. The list is an install setting, and the owner's live check will say which words to drop.
- An element the browser cannot read, off a signed-in site, browses; the tool reads it again before it acts (decision 0892).
