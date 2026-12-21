# 1082. A notice carries the chat's id and, at most, its title

December 20, 2026 · core lane, P22-04

## The question

What may a notice say, given Apple's service carries it and a lock screen shows it?

## The decision

- Its kind in words, as the alert's title: "Keystone needs your answer", "Your reply is ready", "Your task is done".
- The chat's title as the body, by `notify.titles` (on as shipped), except a chat **held for sensitive content** and an **incognito** chat, which never send theirs, whatever the setting says. Incognito is added to the item's rule: a chat the person asked to keep no record of should not leave a line on a lock screen either.
- The chat's id, as `chat_id` for the tap and as the `thread-id` and collapse id; and `keystone_kind`.
- Nothing else: no words of a message, no tool's name, no model.

A card's notice is `time-sensitive`, so it may reach a person in Focus when the app has that capability.

The audit log records each send's kind, device and outcome, and never these words.

## What it costs

A chat's title is written by a model or the person, and may say what the chat is about. The owner can switch `notify.titles` off.

## What would change it

The owner's answer to the item's first question, if it is no.
