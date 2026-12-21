# 1074. The Waymarks relevance bar stays at 0

December 20, 2026 · decided in the knowledge lane, building P12-01

## The question

`knowledge.recall_min_score_waymarks` shipped at 0 "until real scores are seen". P12-01 saw some. Should it move?

## What was seen

On a real Waymarks holding a few invented pages, as the adapter sums them:

| Searched for | Page | Score |
| --- | --- | --- |
| three words, two of them on the page | the page about them | 1.38 |
| the same three words | a page holding only the word both pages hold | 0.00000165 |
| one word that one page holds | that page | 1.38 |
| one word that both pages hold | the right page, then the other | 0.00000213, 0.00000165 |

## The decision

**It stays at 0.** A score says how rare a word is in that person's wiki as much as how well a page fits. The right answer to a one-word question scored 0.000002, because half the pages hold the word. Any bar that would drop the weak second hit in the first search would drop the right page in the last.

Recall is held in by its limits on how many pages and how much text it takes, and by order: the best come first.

## What was set aside

- **A very small bar**, such as 0.001. It would pass on these pages and remove right answers as soon as a word is common.
- **A bar relative to the best hit.** It would be a change to recall for both stores, and wants a real wiki and real questions to judge by.

## What follows

- The setting stays for a person who wants to try one. When the owner's wiki has been in use for a while, real questions can be asked of it and this looked at again.
