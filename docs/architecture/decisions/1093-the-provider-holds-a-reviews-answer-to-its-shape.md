# 1093. The provider holds a review's answer to its shape

December 21, 2026 · agents lane, P10-31

## The question

Decision 1092 read the owner's card, "Keystone could not review this step", as a model that ran out of room. The log line it added showed otherwise within the hour: the answers ended by themselves, 400 to 900 characters long, and were refused, the second try as well as the first. The model answers. It does not keep to "one JSON object and nothing else".

## The decision

- **A request may carry the shape of its answer** (`seam.Request.Answer`, a JSON Schema). Each adapter sends it the way its provider takes it: `output_config.format` for Anthropic, `text.format` for Responses, `response_format` for Chat Completions. The review sends one.
- **What reads the answer is as strict as it was.** The whole answer must be the object. A provider may pass over a schema, and Anthropic's own page says its newest models may stray from one, so nothing is taken on its word.
- **The second try says what was wrong**, in one fixed line after the instruction, and leaves the schema out when the provider refused the first request, since an endpoint may not take one.
- **The log says what kind of answer it was**: words before the object, a fence with more in it, an object that does not read. Never its words.

## Why not another way

- **Finding the verdict inside a longer answer.** The answer may repeat a call's input, which the agent may have copied from a page, and that input can hold a verdict of its own. This is what the strict reading is for.
- **A tool the model must call.** It does the same work, and the seam has no way to make a model call one.

## What stays of decision 1092

The room to think, the low effort and the second try. They were not the cause of the owner's cards.
