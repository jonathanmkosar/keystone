package router

import (
	"github.com/jonathanmkosar/keystone/internal/seam"
)

// The verdict's kind question (P8-07): what the newest message asks for. It
// is asked only when the caller gives Input.Kinds, on the same decision call
// as the step and the effort, so it costs no call of its own. With no verdict
// (one candidate, no decision model, a timeout, a failure) there is no kind.
//
// docs/architecture/research-mode.md, "Suggested before the reply", and
// router.md describe it.

// QuestionKind is the kind question's id.
const QuestionKind = "kind"

// The kinds a message may be sorted as.
const (
	// KindAnswer is an ordinary reply.
	KindAnswer = "answer"
	// KindSearch is a reply that needs a few searches or pages.
	KindSearch = "search"
	// KindResearch is a long report from many sources: research mode.
	KindResearch = "research"
	// KindExtend is a follow-up on the research report in the chat that needs
	// new sources: a small research pass whose findings go into the report as
	// a new version (P8-09). It is offered only in a chat with a report.
	KindExtend = "extend"
)

// KindsAfterReport are the kinds asked in a chat with a finished research
// report (P8-09): P8-07's three, and extend.
var KindsAfterReport = []string{KindAnswer, KindSearch, KindResearch, KindExtend}

// Kinds are the three kinds P8-07 asks about, in the order they are offered.
// P8-09 adds a fourth, extend, for a follow-up on a report.
var Kinds = []string{KindAnswer, KindSearch, KindResearch}

// kindWords describe each kind to the decision model. A kind that is not
// here is described by its id.
var kindWords = map[string]string{
	KindAnswer:   "an ordinary reply from what the model knows or what is in the chat: a fact, an explanation, some writing, a small task",
	KindSearch:   "a reply that needs a few web searches or pages: news, a price, a timetable, one fact to check",
	KindResearch: "a long report from many sources: a question that needs many searches and pages read, compared and cited",
	KindExtend:   "a follow-up on the research report in this chat that the report does not answer and that needs new sources: findings to add to the same report",
}

// kindQuestion is the kind question offering kinds, in that order.
func kindQuestion(kinds []string) seam.DecisionQuestion {
	options := make([]seam.DecisionOption, 0, len(kinds))
	for _, k := range kinds {
		words := kindWords[k]
		if words == "" {
			words = k
		}
		options = append(options, seam.DecisionOption{ID: k, Description: words})
	}
	return seam.DecisionQuestion{ID: QuestionKind, Type: seam.QuestionChoice, Options: options,
		Instructions: "What does the newest message ask for?"}
}

// readKind is the kind a verdict chose and its probability, or nothing when
// the request did not ask the kind question. The verdict was checked against
// the request before this is read.
func readKind(req seam.DecisionRequest, out seam.DecisionResult) (string, float64) {
	asked := false
	for _, q := range req.Questions {
		asked = asked || q.ID == QuestionKind
	}
	if !asked {
		return "", 0
	}
	a, ok := out.Answer(QuestionKind)
	if !ok {
		return "", 0
	}
	return a.Choice, a.Probabilities[a.Choice]
}
