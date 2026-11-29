package loadtest

import (
	"keystone/internal/seam"
	"keystone/internal/turn"
)

// offersProposal says a call's tools hold propose_research, whose call gets
// agents.propose_research_text in its standing instructions (P8-08).
func offersProposal(offered []seam.Tool) bool {
	for _, d := range offered {
		if d.Name == turn.ProposeResearchTool {
			return true
		}
	}
	return false
}
