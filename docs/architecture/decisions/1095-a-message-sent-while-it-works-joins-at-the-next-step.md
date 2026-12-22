# 1095. A message sent while it works joins at the next step

December 22, 2026 · agents lane, P24-01

## The question

Until now nothing could be sent while a reply was being written: the composer's button was Stop. The owner asked for steering, phase 24 of the plan, before phase 23 (the mandate) and phase 25 (the sandbox), which the plan had put first. How far does it reach in the turn code, and what does a message do to a step that is under way?

## The decision

- **A message sent while a turn works does one of three things:** joins it at its next step, is answered after it, or stops it and is answered next. The person's default is `chats.message_while_working`, shipped as join.
- **A tool call is never cut in half.** The call that runs is finished. A later call of the same step that changes something is held back until the model has read the message, because the message may say not to. One the person approved on its card runs: they have already answered for it. A call that only reads runs.
- **A message closes a card that waits.** The call does not run, the model reads the message, and asks again if the step is still wanted. So one held step no longer holds the chat.
- **A message sent during the last words is answered in the same turn**, after the reply.
- **A joined message is the person's own.** It is given to the review of a later step beside what they first asked (decision 1051), so asking for something on the way is asking for it. That is all phase 24 needed of phase 23: the review already judges by the person's words, and those words now grow.
- **Nothing is lost.** A message is a row until it is read. A turn that ends or fails first answers it in a turn of its own; a restart does the same. After a plain Stop a message that was to join is put in the chat with no reply, because the person said stop after it.
- **A message with files is answered after.** A turn picks its model for the images it began with.
- **A message cannot join research's or a wiki job's chat**, whose steps code writes. It is answered after.

## Why not another way

- **Stopping the model in the middle of a step.** What it had thought is lost and paid for again. Send now does it when the person wants it.
- **Letting every planned call run first.** "Do not send it" would arrive after it was sent.
- **Asking which of the three each time.** The default is right nearly always, and the waiting message has Send now and Take back under it.
- **Searching the person's knowledge again for each message.** Recall decides which models a turn may go to before it starts. The lookups are offered in every step, so the model can search for itself.
