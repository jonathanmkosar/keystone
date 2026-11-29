// Location when the agent needs it (P10-08): Settings → General → Location,
// the person's answer for get_location as one control: Allowed (the policy
// always), Ask first (ask) or Off (never). It is the same answer the card's
// "Allow for my account" gives, and the Approvals screen lists the tool
// too. It is drawn at the top of the Location group, from GET /api/v1/tools,
// and kept with PUT /api/v1/tools/get_location/policy as soon as it is
// chosen. There is no mockup of it: it is built from the tokens, as a row
// of the General screen, and is provisional.

import { useEffect, useId, useRef, useState } from "react";
import { ApiError, listToolPolicies, setToolPolicy } from "./api";
import { accessChoices, accessLine, locationTool } from "./locationAsk";

export function LocationAccess({ onSignedOut }: { onSignedOut: () => void }) {
  const [policy, setPolicy] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [saved, setSaved] = useState(false);
  const id = useId();
  const signedOut = useRef(onSignedOut);
  signedOut.current = onSignedOut;

  // Read once, when the screen opens.
  useEffect(() => {
    let live = true;
    listToolPolicies().then(
      (r) => live && setPolicy(r.tools.find((t) => t.name === locationTool)?.policy),
      (e) => {
        if (!live) return;
        if (e instanceof ApiError && e.kind === "signed-out") signedOut.current();
        else setError("Your answer for the location could not be read.");
      },
    );
    return () => {
      live = false;
    };
  }, []);

  useEffect(() => {
    if (!saved) return;
    const t = setTimeout(() => setSaved(false), 2500);
    return () => clearTimeout(t);
  }, [saved]);

  async function choose(next: string) {
    setBusy(true);
    setError("");
    setSaved(false);
    try {
      setPolicy((await setToolPolicy(locationTool, next)).policy);
      setSaved(true);
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
      else setError("Your answer for the location could not be changed.");
    } finally {
      setBusy(false);
    }
  }

  if (policy === undefined && !error) return null;
  return (
    <div className="sg-row location-access" data-setting="location.access">
      <div className="sg-head">
        <span className="sg-title">
          <span className="sg-open" id={`${id}-name`}>
            Agents may use my location
          </span>
        </span>
        <span className="sg-side">
          <select className="input sg-select" aria-labelledby={`${id}-name`} aria-describedby={`${id}-line`} value={policy ?? "ask"} disabled={busy || policy === undefined} onChange={(e) => void choose(e.target.value)}>
            {accessChoices.map((c) => (
              <option key={c.policy} value={c.policy}>
                {c.label}
              </option>
            ))}
          </select>
        </span>
        <span className="sg-line" id={`${id}-line`}>
          {accessLine(policy ?? "ask")}
          <span className="set-ok" role="status">
            {saved ? " Saved." : ""}
          </span>
        </span>
      </div>
      {error && (
        <p className="form-error sg-error" role="alert">
          {error}
        </p>
      )}
    </div>
  );
}
