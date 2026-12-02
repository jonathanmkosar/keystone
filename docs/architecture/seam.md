# Model seam: the internal format

Folder: `internal/seam`

Keystone's own shape for a model call and its streamed reply. Everything outside the adapters speaks this format. Each adapter translates it to and from one provider's format, so no provider's format leaks into chats, context, tools or the interface.

Today the folder holds the format and the one interface every provider implements. The fake provider has its own doc, [fake-provider.md](fake-provider.md). The registry has its own doc too, [models.md](models.md). The three adapters, routing, the budget and usage records arrive with P3-04 to P3-08.

## Content blocks

A `Block` is one piece of content. Its `type` says which fields it uses. A field that does not belong to the type must be empty.

| Type | Fields | Notes |
| --- | --- | --- |
| `text` | `text` | Never empty. |
| `image` | `media_type`, and `data` or `ref` | The media type starts with `image/`. |
| `file` | `media_type`, `name`, and `data` or `ref` | |
| `tool_call` | `id`, `name`, `input` | `input` is a JSON object. |
| `tool_result` | `id`, `content`, `is_error` | `id` is the tool call's id. `content` holds text, image and file blocks. |
| `thinking` | `text`, `signature` | The signature is the provider's own proof, and goes back unchanged. A withheld thinking block has a signature and no text. |

`data` is the bytes, sent inline. `ref` names a file in the tenant's `files/` folder by its hash. A block has one or the other. Whoever builds the call for a provider reads the file behind a `ref`.

## Messages and requests

A `Message` is a `role`, `user` or `assistant`, and its blocks. Tool calls and thinking belong to the assistant. Tool results come back in a user message.

A `Request` is one model call:

- `model`: the registry name. Empty means the routing rules choose.
- `system`: the standing instructions, as text blocks. There is no system role.
- `messages`, and the `tools` on offer. Each tool has a name, a description and a JSON Schema for its input.
- `max_output_tokens` and `thinking_tokens`. Zero means the model's own limit, and no thinking.
- `effort`, since P14-01, optional: `low`, `medium`, `high`, `xhigh` or `max`, how hard the model is asked to work. Empty leaves the call as it was before effort existed, and the field is then left out of the JSON. When both are set, `effort` wins over `thinking_tokens`. Each adapter turns it into what its provider takes ([adapter-anthropic.md](adapter-anthropic.md), [adapter-responses.md](adapter-responses.md), [adapter-chat-completions.md](adapter-chat-completions.md)); the fake provider ignores it. `Efforts` lists the levels, lowest first, and `Effort.Known` says whether a value is one of them.
- `cache`, since P5-03, optional: the request's cache points. `start` is how many system blocks, from the first, are the standing start, the same on every call of a chat; `history` is how many messages, from the first, an earlier call of the chat sent too. An adapter whose provider caches only where it is told turns them into marks; the others ignore them. The context builder sets them ([caching.md](caching.md)).

`ValidateRequest` also checks the tool calls across messages: every tool result answers a call in an earlier message, no call is answered twice, and no call id is used twice. Cache points must lie inside the request. An effort must be one of the five levels, spelt as above.

## The stream

A reply arrives as `Event` values. Like a block, an event has a `type` that says which fields it uses.

| Type | Fields | Meaning |
| --- | --- | --- |
| `start` | `model` | The stream opens. |
| `block_start` | `index`, `block` | A text, thinking or tool call block opens. A tool call carries its id and name. |
| `block_delta` | `index`, and `text`, `input` or `signature` | More of the open block. `input` is a piece of JSON text, whole only when the pieces are joined. |
| `block_stop` | `index` | The block is complete. |
| `stop` | `stop_reason`, `usage` | The reply is complete. |
| `error` | `error` | The call failed. Nothing follows. |

Blocks open and close one at a time, in order of `index` from zero.

Stop reasons: `end`, `tool_call`, `max_tokens`, `refused`.

An `Error` has a `kind`, a `message` and `retryable`. Kinds: `auth`, `rate_limited`, `overloaded`, `too_long`, `invalid`, `unavailable`, `other`. Routing reads the kind to decide whether to retry or fall back. An adapter must never put a key in the message.

## Usage

`Usage` is the token count of one call, carried by the `stop` event.

- `input_tokens`: input that was neither read from nor written to the provider's cache.
- `output_tokens`: everything the model wrote, thinking included.
- `cache_read_tokens` and `cache_write_tokens`.
- `thinking_tokens`: the part of the output spent on thinking.
- `estimated`: true when Keystone counted because the provider did not report.

The first four do not overlap, so `Total` is their sum. Providers count cached input in different ways, and each adapter converts to this one. Cost is not here: it is worked out from the registry's prices when the call is recorded.

## Collecting a stream

- A `Collector` takes events one at a time and builds a `Response`: the model, the assistant message, the stop reason and the usage. It refuses an event that is malformed or out of order. An `error` event comes back from `Add` as the `*Error` itself.
- `Partial` gives what has arrived so far, for a turn that is cancelled or fails. An open tool call is left out, because half its input is no use.
- `Collect` does the same for a whole list of events.
- `Events` goes the other way: it turns a `Response` into the shortest stream that collects back to it. The fake provider builds on it.

A block that opens and closes with nothing in it is dropped. A tool call that receives no input gets `{}`.

## Providers

A `Provider` is anything that answers a `Request` with a stream: each of the three adapters, and the fake. It has one method.

```go
Stream(ctx context.Context, req Request, emit func(Event) error) error
```

`Stream` calls `emit` once for each event, in order, and returns when the stream is over. It never calls `emit` from another goroutine.

- A call that works ends with a `stop` event, and `Stream` returns nil.
- A call that fails ends with an `error` event, and `Stream` returns that `*Error`. A reply that breaks off before its `stop` event is a failure too. The fake reports it as `unavailable` and retryable, and the adapters should do the same. So nil always means the reply is whole.
- When `emit` returns an error, `Stream` sends nothing more and returns that error. This is how a receiver that has gone away ends the call.
- When the context is cancelled, `Stream` sends nothing more and returns the context's error. This is how a turn is stopped.

A collector's `Add` is an `emit`, so a caller can pass it as it is, or wrap it to send each event on to a browser first.

`Call` is for a caller that wants the whole reply and not the stream, such as a title or a summary. It runs a provider through a collector and returns the `Response`, or the call's `*Error`.

A provider is safe to use from several goroutines at once. Decision [0015](decisions/0015-a-provider-streams-through-a-callback.md) says why `emit` is a function and not a channel.

## Decision calls

Since P14-02 a decision is a call of its own, in `decide.go`, as an embedding is (decision [0630](decisions/0630-a-decision-is-a-call-of-its-own-and-a-decision-model-takes-nothing-else.md)). A decision model takes a state and typed questions and answers each with a probability for every option; it writes no reply.

```go
type Decider interface {
    Decide(ctx context.Context, req DecisionRequest) (DecisionResult, error)
}
```

- `DecisionRequest`: `model` (the registry name), `state` (the text the questions are about) and `questions`, in order. Each question has an `id`, `instructions`, a `type` (`choice`, `yes_no` or, since P14-09, `score`) and `options`, each an `id` and an optional `description`. A choice has 2 to 255 options. A `yes_no` question's options are always `yes` and `no`; it may list them to describe them, and nothing else. A `score` question's options are its levels, 2 to 255, with the ids `0`, `1` and so on in order, each with a description (`LevelIDs(n)` gives the ids). Ids are 1 to 100 ASCII letters, digits, dots, dashes and underscores. Each question is answered on its own.
- `DecisionResult`: `model`, `answers` (one for each question, in the request's order: the question's id, the `choice`, and `probabilities`, a number from 0 to 1 for every option and no other, summing to one within a hundredth, and for a score question `score`, from 0 to the highest level) and `usage`, zero when the endpoint did not count.
- `ValidateDecisionRequest` refuses a request with no model, a blank state, no question, an id used twice or of the wrong shape, a question with no instructions, a choice of one option or an option twice, a `yes_no` with another option, and another type. `ValidateDecisionResult(req, res)` refuses a result that does not answer its request, or whose choice is not its most probable option (decision [0631](decisions/0631-a-decision-answer-holds-a-probability-for-every-option-and-the-choice-follows.md)).
- `OptionIDs(q)` is a question's option ids, `yes` and `no` for a `yes_no`; `ChoiceOf(ids, probabilities)` is the most probable, the earlier on a tie; `res.Answer(id)` finds one answer. `EncodeDecisionRequest` and `DecodeDecisionRequest` are how the audit log holds the request.

A Decider follows a provider's rules: safe from several goroutines, no key in an error, a failure as a `*Error`, and a done context returned as itself. An adapter whose provider decides has the method beside `Stream`: the systemone adapter and the fake ([adapter-systemone.md](adapter-systemone.md), [decision-calls.md](decision-calls.md)).

## JSON

Every type has JSON tags, and that JSON is how the format is stored and sent: in the chat record, the audit log, the API's event stream and the fake provider's fixtures. The `Encode` functions validate before writing. The `Decode` functions refuse an unknown field and validate after reading.

Since P9-02, `Images(r)` counts the image blocks a request carries, in its messages and in tool results. The three real adapters refuse a request where it is more than zero for an entry without `vision` ([uploads.md](uploads.md), decision [0383](decisions/0383-the-adapters-refuse-an-image-to-a-model-without-vision.md)).

## Checked by

`go test ./internal/seam`. Since P14-02, each way a decision request or result is refused, a request that goes through JSON and comes back the same, rounding within a hundredth taken, and a tie going to the earlier option. Every block type and every event type goes through JSON and comes back the same. Every block type a model can write goes through a stream and comes back the same. Malformed blocks, messages, requests, events and out-of-order streams are each refused. `Call` returns a whole reply, the stream's own error, an error for a stream with no stop event, and the context's error when the call is cancelled.

## Not here yet

- What a call needs (vision, privacy, a cost ceiling) is part of routing, P3-08.
- Cache markers on blocks come with caching, P5-03, and the Anthropic adapter. Built since as the request's cache points, which say where the stable parts end and leave the marks to the adapter (decision [0331](decisions/0331-the-seam-carries-cache-points-and-the-anthropic-adapter-makes-four-marks.md)).
- Embedding calls get their own small request shape in P6-08. Built since, in `embed.go`: `EmbedRequest` (the model's registry name and the texts, none blank), `EmbedResponse` (one vector for each text, in order and of one size, and the usage, of which only `input_tokens` is used), and `Embedder`, whose one method, `Embed(ctx, request)`, returns the whole answer or a `*Error`, as a provider's call does. `ValidateEmbedRequest` and `ValidateEmbedResponse` refuse a blank text, a missing or extra vector, two sizes, a number that is not finite and a vector of zeros; `EncodeEmbedRequest` and `DecodeEmbedRequest` are how the audit log holds the request. An adapter whose provider can embed has the method beside `Stream` (decision [0410](decisions/0410-embedding-is-a-call-of-its-own-on-the-seam.md), [embeddings.md](embeddings.md)).

Since P3-08 there is one more kind, `spend_cap`: Keystone did not send the call, because it could take the tenant past its monthly spend cap ([usage.md](usage.md)). No provider gives it.
