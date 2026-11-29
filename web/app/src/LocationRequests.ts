// Location when the agent needs it (P10-08): the page's side of get_location.
// When a turn's stream brings a pending location_request, this page asks the
// browser for one position, rounded in location.ts before anything holds it,
// and answers the request with it, or with the browser's refusal. Nothing
// here runs on load, on a timer of its own or on a watch: only a request the
// server sent, after the person allowed get_location (decision 0603 as
// decision 0821 changes it). The pure part is locationAsk.ts.

import { answerLocationRequest } from "./api";
import { askPosition, type GeoLike } from "./location";
import { answerBody, browserTimeoutMs, onLocationRequest, settleMs, shouldAnswer, type LocationRequest } from "./locationAsk";

/** The ids this page has taken, or seen settled. */
const seen = new Set<string>();

function browserGeo(): GeoLike | undefined {
  return typeof navigator !== "undefined" && "geolocation" in navigator ? (navigator.geolocation as unknown as GeoLike) : undefined;
}

function answer(r: LocationRequest) {
  if (!shouldAnswer(r, seen, Date.now())) return;
  seen.add(r.id);
  const secure = typeof window !== "undefined" && window.isSecureContext;
  void askPosition(browserGeo(), secure, { on: true, decimals: r.decimals, timeoutMs: browserTimeoutMs(r) }).then((got) =>
    answerLocationRequest(r.chat_id, r.turn_id, answerBody(r, got)).catch(() => {
      // Answered by another page, or the wait ended: the tool goes on without it.
    }),
  );
}

onLocationRequest((r) => {
  if (r.status !== "pending") {
    seen.add(r.id); // settled: a replay of its pending event is passed over
    return;
  }
  // A stream read again from its first event brings the request's end in
  // the same moment, so the page waits a little before it asks.
  setTimeout(() => answer(r), settleMs);
});
