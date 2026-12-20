# 1066. Speech obeys fixed rule 3: a held chat is listened to on the device or not at all, and a reply is only ever spoken on the device

December 20, 2026 · decided in P10-02

## The question

Fixed rule 3: content from a sensitive space reaches only models the registry marks local or trusted. A chat that has been given such content is held to those models. Voice mode adds two new ways words can leave the machine: the person's speech, on its way to being text, and the reply, on its way to being sound. A browser's recognizer that sends audio to its maker is not local, and neither is a cloud voice that is sent the reply's words. What does voice mode do in a held chat?

## The decision

- **Listening in a held chat is on the device, or it does not happen.** The machine opens a recognizer in a held chat only when the browser has said it can recognize the language on the device, and then asks it to (`processLocally`), whatever `voice.mode_on_device` says. Otherwise no recognizer is opened: voice mode says the chat holds sensitive content, that this browser sends speech to its maker, and to type instead. This holds for the recognizer that listens for an interruption too, which hears the reply itself. A chat that becomes held while voice mode listens through the browser maker's service stops being listened to at once, and the words not yet in the box are dropped.
- **A reply is spoken by a voice on the device, in every chat.** Not only in a held one: the page learns that a chat became held only when the turn that made it so has ended, after its reply was spoken. So the rule is the same everywhere and there is nothing to race: `pickVoice` takes only voices the browser marks as on the device, and the screen's speaker refuses any other. A device with no voice of its own shows the reply and does not speak it.
- **Whether a chat is held is asked of the server, afresh, before the microphone opens.** A recognizer that is not the device's is opened only once the chat's model route has answered `held: false`, asked since the turn last took a step (a block of the reply, or a tool's result). The server marks a chat held before it gives a model the content, so an answer asked for after a reply began to be written covers all of it, and no piece of a reply is spoken beside such a recognizer before that answer. Each later step is asked about again. The model picker's own copy is not enough: it is read only when a turn ends.
- **Not told counts as held.** When the server does not answer, or not within `voice.mode_start_wait`, voice mode does not listen and says that it could not tell; the reply is spoken without listening for an interruption.
- **The same for dictation.** The microphone beside voice mode's button uses the same recognizer, so it keeps the same rule: the server is asked first, and in a held chat it listens on the device or says why it does not.
- **It is the page's rule, kept by the page.** The server never receives audio, so it has nothing to refuse. The `voice mode` check reads the lines the rule rests on, and the tests prove the behaviour with a fake recognizer and a fake voice.

## Why

- The owner's instruction for this item: what is said in a chat held for sensitive content goes only to a local or trusted model, and a browser's recognition that sends audio to its vendor is not local.
- A browser that cannot say it recognizes on the device is treated as one that does not: Safari's recognizer may stay on the phone, but cannot be asked, so it is not trusted with a held chat.
- Speaking with the device's voice everywhere costs only the choice of a cloud voice, and removes a rule that would otherwise depend on timing.

## What it costs

- In a held chat on a browser without on-device recognition, today every browser but Chrome with the language installed, voice mode speaks replies and does not listen: the person types.
- The first spoken message of a new chat is heard before anything could have made the chat held. A chat is held by what it is given, not by what the person is about to say.
- Dictation in a held chat used to work in Chrome, Edge and Safari through the maker's service, and no longer does. The keyboard's own dictation still types into the box: that is between the person and their device.
- A tool that brings sensitive content while the person is speaking over the turn is learned of one request later, and the microphone closes then.
- One small request to the server each time voice mode or dictation starts to listen in a chat, and for each step of a turn while it listens or is about to speak.
