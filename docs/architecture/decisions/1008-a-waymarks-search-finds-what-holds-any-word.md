# 1008. A Waymarks search finds what holds any word

December 3, 2026 · decided in the knowledge lane, on the owner's go-ahead that day

## The question

Recall searches a person's knowledge store with the words of their newest message and expects a page that holds any one of them to be found. The built-in store works that way. Waymarks does not: its search wants every word in one page, and treats only the last word as the start of a longer one. A message of several words therefore recalled nothing from Waymarks, however much the store held on the subject, and the model's own search tool had the same fault.

It was not caught because the stand-in Waymarks in the adapter's tests found a page on any word. The real one was read, not guessed: `matchExpr` in Waymarks' `internal/store/search.go` joins the quoted words with `AND`.

Where is it put right: in recall, in the adapter, or in Waymarks?

## The decision

**In the adapter, and in the interface's own words.** `knowledge.Query` now says what every caller already assumed: a thing that holds any word of the text is found. The Waymarks adapter keeps that promise (`internal/knowledge/waymarks/anyword.go`):

- A search of one word is one call, as before.
- A search of more words is asked of Waymarks once whole and once for each of its first words, up to `knowledge.waymarks_search_any_words` (12), side by side. A page or source any of them finds is one result.
- A result's score is the sum of its scores for each word alone. Waymarks' score is a sum over the words that matched, so this is the score a search for any of the words would have given. A result the whole search found keeps that score when it is higher.
- Best first, a tie by kind and then id, cut to the limit asked for.
- At 0 the setting gives Waymarks' own search back.

The shared tests every store must pass now hold a search of three words that no one thing holds together. The reference store in those tests has a fault that asks for every word, and the tests must catch it. The stand-in Waymarks now wants every word, as the real one does.

## Why

- **The adapter is where a store's manners are turned into Keystone's.** Recall is a guard that reads no setting and knows no store. A second rule there for one adapter would be the wrong place.
- **Waymarks is not changed.** It is another project with its own choices, and its search is right for a person typing into a search box. Keystone asks it more questions instead.
- **The whole search is still asked.** A page that holds every word may sit too far down each word's own list to be seen there. Asked whole, it is found, and it is first.
- **The words are capped.** Each word is a call. Twelve covers a sentence after recall has dropped the words it ignores; a pasted paragraph does not become fifty calls.

## What it costs

- Up to 13 calls to Waymarks for one search, where there was one. They go out together, each under `knowledge.waymarks_timeout`, and recall as a whole is still under `knowledge.recall_timeout`. An error of any one is the search's error.
- More is recalled. Before, almost nothing was. `knowledge.recall_min_score_waymarks` ships at 0, so a page that holds one common word of a message passes, up to `knowledge.recall_max_items`. Waymarks scores a rare word above a common one, which orders them well; a real cutoff waits on scores from the owner's own instance.
- Each word searched alone is also matched as the start of a longer word, because Waymarks does that to the last word of any search. `ticket` finds `tickets`, which helps, since Waymarks does not stem. A short word finds more than it should.
- Words past the cap are in the whole search only.

## What would change it

Waymarks gaining a search for any word: then one call does it, and the setting goes to 0 or the adapter asks for that mode. Scores seen on the owner's instance, to set the threshold.
