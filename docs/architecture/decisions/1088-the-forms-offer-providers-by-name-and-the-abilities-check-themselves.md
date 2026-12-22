# 1088. The forms offer providers by name, and a model's abilities check themselves

December 21, 2026 · interface lane, P11-01

## The question

Storing a key asked for a name of the person's own choosing, and adding a model asked for an adapter, an address and that same name again. The owner asked what to put as the name, and then: "in the provider should drop down box of available providers". Of the abilities: "Be able to check as you select", since no model has all of them.

## The decision

- **A list of providers**, `models.Providers()`, each with a label, the adapter that speaks its API, its base address and the name its key is kept under. `GET /api/v1/models` gives it, so the web page and the phone offer the same ones.
- **Add a key** asks whose key it is and says the name it is kept under. Something else brings back the box for a name.
- **Add a model** starts with the provider, which fills in the adapter, the endpoint and the key's name. All of them stay in sight and can be changed. The provider is not stored: it is read back from the adapter and the endpoint.
- **The list is an offer.** An entry is checked as before and may name any endpoint and any key.
- **Each ability says what it is.** Ticking `embedding` or `decision` clears the others, and ticking one of a chat's clears those two. The registry refuses `decision` beside another already (decision 0630); an embedding model takes embedding calls only, so the form treats it the same.

## Why not another way

- **The list as a setting.** An address and the API spoken at it are facts about a provider that belong with the adapters. A person whose provider is not there, or whose address differs, types it.
- **Prices and model names as well.** They change often, and a stale price is worse than an empty box.

## What it costs

A provider that moves its address needs a release, or a person to type the new one. Of the list, only Anthropic and OpenAI have adapters written for them; the others are called through the Chat Completions API they each offer, and no live reply from any of them has been checked.
