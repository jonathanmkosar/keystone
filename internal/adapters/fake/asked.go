package fake

import "github.com/jonathanmkosar/keystone/internal/seam"

// onlyAsked is a copy of a script's answers less any to a question the
// request did not ask, in the script's order (P8-07). The router asks the
// kind question only for a person's own message, so one recorded verdict
// serves a request with it and one without. An answer the request asked for
// and the script left out is still missing, and the call is refused as
// before.
func onlyAsked(req seam.DecisionRequest, answers []seam.DecisionAnswer) []seam.DecisionAnswer {
	asked := map[string]bool{}
	for _, q := range req.Questions {
		asked[q.ID] = true
	}
	out := make([]seam.DecisionAnswer, 0, len(answers))
	for _, a := range answers {
		if asked[a.Question] {
			out = append(out, a)
		}
	}
	return out
}
