# 1092. A small call leaves room to think, and a review is asked twice before a card

December 21, 2026 · models lane, P3-04 and P10-31

## The question

After decision 1090 the owner's briefing was still stopped by a card: "Keystone could not review this step, so it asks." The server's log said the model's answer was not a verdict. The review allows its answer a few hundred tokens and asks for no thinking. The current Claude models cannot be told not to think, their thinking counts against the same limit, and the Anthropic adapter passed over the ask without a word. So the room could be gone before the first word of the verdict. Every small call Keystone makes is open to the same: a chat's title has 40 tokens.

## The decision

- **Room to think besides** (`routing.For`). A call that allows its reply fewer than 4,000 tokens, and does not say how hard to think, is given 4,000 more when its model thinks and is not told not to by a word its entry lists. Never more than the model writes, and not for a model whose window is under 32,000. The spend cap and a run's budget are asked about the larger call.
- **Low effort for a call that asks for no thinking**, from an Anthropic model that takes an effort.
- **A review is asked twice.** One that failed, ran out of time or gave no verdict is made once more before its card. A verdict of no is final, and the spend cap is not asked twice. The review's own room goes from 600 to 4,000 tokens and its time to 2 minutes, for a local model that thinks.
- **The log says how a bad answer ended**, and how long it was. Never its words.

## Why not another way

- **Reading a verdict out of an answer with words around it.** A call's input could then answer for the judge. What counts as a verdict is unchanged, and so is the check on it.

## What it costs

A model that thinks more than it should has more room to do it in. A small call from such a model can cost a few cents more at worst; most stop long before.

The cause is read from the log and the code, and not seen in the answer itself, which Keystone does not keep. Whether the briefing now runs through is the owner's to see.
