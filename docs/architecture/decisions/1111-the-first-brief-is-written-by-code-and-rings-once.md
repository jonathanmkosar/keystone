# 1111: The first brief is written by code, and rings once

December 30, 2026.

## The question

P22-09 brings a brief before mail and before a model that sorts it. What is in it, when does it make a sound, and does it go through the tunnel?

## The choice

**It is on from the start** (`brief.on`). It reads the calendar the person connected and their own list, and sends nothing anywhere.

**No model has a part in it.** It is also what a later brief falls back to when the model is not there.

**Its notice is on from the start.** `notify.kinds` ships as `approval,reply,job,brief`, and P22-04's check holds that. Someone who set the kinds themselves keeps theirs.

**An empty brief makes no sound.** The page says "Nothing today." A notice every morning that says nothing teaches a person to ignore it. The spec has a notice either way.

**Quiet hours do not stop the brief on time.** The person set its hour. One written more than an hour late is held to quiet hours as anything else, and is not sent later: it is on the page.

**Stopping a repeated event stops the series**, not one day of it.

**`brief.over_tunnel` waits for mail** (P22-13). What is in this brief already goes through the tunnel when the person asks about their calendar in a chat, so a page that hides it there would protect nothing.

## What was left

Three dismissals turning a thing down by themselves, and the count of what was left out, are P22-14.
