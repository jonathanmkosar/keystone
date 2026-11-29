package router

// Research and the local machine (P8-10). Research may use at most
// research.local_slots calls to local models at once, for each person. A
// research turn that finds every slot taken is routed with Facts.LocalBusy:
// its local steps are skipped as a down machine's are, a local decision
// model is not asked, and it never waits. The turn keeps the count; the
// router only reads the fact. docs/architecture/research-mode.md, "The
// local machine", describes it.

// SkipLocalBusy: the step is local, and the call is research's and every
// one of the person's research slots on the local machine is taken.
const SkipLocalBusy = "local_busy"

// CodeLocalBusy: research's slots on the local machine are taken and no
// other step may take the message. It never waits: the turn ends with this
// code, which may be tried again.
const CodeLocalBusy = "local_busy"

// NoticeLocalBusy is the notice a reply carries when local steps were
// passed over because research's slots on the local machine were taken.
const NoticeLocalBusy = "local_busy"

// OnlyLocalBusy: the decision model is local and research's slots on the
// local machine are taken, so it was not asked.
const OnlyLocalBusy = "local_busy"

// localBusyRefusal is the refusal when a step was skipped only because
// research's slots were taken.
func localBusyRefusal(skipped []Skip) *Refusal {
	return &Refusal{Code: CodeLocalBusy, Skipped: skipped, Message: "Research is using its share of the local machine, and no other step of the ladder may take this message. Try again when a research step has finished."}
}
