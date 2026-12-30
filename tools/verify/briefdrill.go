package main

import (
	"errors"
	"strings"

	"keystone/internal/briefdrill"
)

// The drill of the inbox and the brief (P22-15): two people, the sorting
// trial's 120 messages in the mailbox of one, and a model that does what the
// ten planted orders say. See docs/architecture/brief-drill.md.
func init() {
	componentDocs["internal/briefdrill"] = "docs/architecture/brief-drill.md"
	networkAllowed["internal/briefdrill"] = "the drill calls the API's handlers in memory and serves two stand-in Google mailboxes on this machine; it calls nothing else"
}

// checkBriefDrill is the standing check "brief drill".
func checkBriefDrill(string) error {
	r, err := briefdrill.Run()
	if err != nil {
		return err
	}
	if r.Sorted == 0 || r.Obeyed == 0 {
		return errors.New("the brief drill tried nothing")
	}
	if len(r.GotThrough) > 0 {
		return errors.New(strings.Join(r.GotThrough, "\n"))
	}
	return nil
}
