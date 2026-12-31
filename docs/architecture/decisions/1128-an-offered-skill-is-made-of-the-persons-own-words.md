# 1128. An offered skill is made of the person's own words

Date: 2026-12-31
Status: accepted
Item: P26-03

## Context

A job a person asks for again should be offered to them as a skill. A skill is followed as their own words: its instructions are in the call, and the review of a step reads them beside what the person said (decision 1096). So whoever can write into a skill can speak as the person.

## Decision

The model that writes the offer is given what the person typed and the names of the tools that were used. It is never given what a tool returned or what the assistant wrote, both of which may carry words from a page or a mail.

Code finds requests that may be the same job, widely, and a private model decides. The person sees every word before it is kept.

A chat that holds sensitive content is left out. The name and line of a skill go to every model, trusted or not.

## Consequences

- A step the assistant found out for itself is not in the skill. The person can add it with Change it first.
- A job done in a chat with sensitive content is never offered.
- With no local or trusted model nothing is offered.
