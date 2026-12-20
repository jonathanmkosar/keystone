package main

import (
	"errors"

	"keystone/internal/isolationdrill"
)

// adminDrill is the second part of the standing check "admin isolation"
// (P15-05): a person's chats, titles, files, memory, traces and audit log
// hold marker words, some of them in calls that fail; an admin calls every
// admin route, and every route of the person's; and no mark is in a reply or
// in a line of the server's log. The folder and the server are the drill's
// own, so it takes nothing from root.
func adminDrill(string) ([]string, error) {
	r, err := isolationdrill.RunAdmin(drillAdmin)
	if err != nil {
		return nil, err
	}
	if len(r.Attempts) == 0 {
		return nil, errors.New("the admin's drill tried nothing")
	}
	return r.Reached, nil
}
