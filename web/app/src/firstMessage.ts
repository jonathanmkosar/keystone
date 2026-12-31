// The first message of a chat that was just made, from the new chat or from
// a project's page: what the person picked before there was a chat goes to
// it, and then the message.

import { applyNewChatConnectors } from "./ConnectorMenu";
import type { SentPosition } from "./location";
import { adoptNewChatPick } from "./modelPicks";
import { newChatKey as researchKey, sendAsResearch } from "./researchCalls";
import { applyNewChatStyle } from "./StylePicker";
import { applyNewChatThinking } from "./ThinkingPicker";
import { send } from "./turns";
import { messageWith } from "./uploads";

export async function sendFirst(personId: string, chatId: string, text: string, files: File[], location?: SentPosition): Promise<void> {
  await applyNewChatConnectors(personId, chatId); // the tools menu's switches (P7-04)
  await applyNewChatStyle(personId, chatId); // the style picker's pick (P9-05)
  await applyNewChatThinking(personId, chatId); // the Thinking control's pick (P10-17)
  // The Research control was on (P8-04): the message is a research question.
  if (sendAsResearch(researchKey(personId), chatId, text)) return;
  send(chatId, text, adoptNewChatPick(personId, chatId), files.length > 0 ? () => messageWith(chatId, text, files) : undefined, location);
}
