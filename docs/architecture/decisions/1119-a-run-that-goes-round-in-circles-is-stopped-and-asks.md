# 1119: A run that goes round in circles is stopped, and asks

December 30, 2026.

An agent that keeps making the same call used to go on until its step limit, which is generous on purpose (decision 1091). The breakers stop it earlier (`internal/turn/breaker.go`, P23-01).

**What trips one.** The same call with the same result 6 times, the same call failing the same way 4 times, or calls refused in 3 steps in a row. Each is a setting in `settings/agents.json`, and 0 is off.

**Only when nothing new came of it.** A successful result the turn has not seen before starts the count again. So a test that fails again after an edit is not a circle, and two calls made in turn, each with the same answer, are.

**Refusals are counted by step.** A model makes the calls of one step together, before it can read that the first was refused. Three cards turned down at once are one no.

**It is told first, and ended only if it does not listen.** The result that tripped the breaker says so, and asks the model to say what it tried and to ask one plain question. Most models then end in their own words. One that calls a tool all the same has none run, and the turn ends with a note, with the stop reason `step_limit` that both screens already draw.

**A message from the person starts the count again.** What was in the way may not be any more.

**A loop goes on the problems list, a refusal does not.** Turning something down is the person's own choice and not a fault. An incognito chat leaves no row.

What it costs: a tool that is asked over and over whether something is ready, and that says the same words each time, is stopped at the sixth. The person can say "go on".
