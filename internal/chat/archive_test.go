package chat

import (
	"errors"
	"strings"
	"testing"

	"github.com/jonathanmkosar/keystone/internal/seam"
	"github.com/jonathanmkosar/keystone/internal/tenant"
)

// Archived chats (P10-13): set aside, kept whole, out of the person's list,
// and back on a new message. Every title here is invented.
func TestArchivedChatsAreLeftOutAndComeBackOnAMessage(t *testing.T) {
	a, b := twoStores(t)
	pots, kiln, glaze := newChat(t, a, "Throwing pots"), newChat(t, a, "Kiln firing"), newChat(t, a, "Glaze recipes")
	say(t, a, kiln.ID, 0, seam.RoleUser, "How long does a bisque firing take?")
	names := map[string]string{pots.ID: "pots", kiln.ID: "kiln", glaze.ID: "glaze"}
	list := func(f Filter) string {
		t.Helper()
		chats, err := List(a, f)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, c := range chats {
			out = append(out, names[c.ID])
		}
		return strings.Join(out, " ")
	}

	if _, err := Star(a, kiln.ID, true); err != nil {
		t.Fatal(err)
	}
	before := mustGet(t, a, kiln.ID)
	got, err := Archive(a, kiln.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Archived || !got.Starred || !got.Active.Equal(before.Active) {
		t.Errorf("the archived chat reads back as %+v: it should be archived, keep its star and keep its place", got)
	}
	if again, err := Archive(a, kiln.ID, true); err != nil || !again.Archived {
		t.Errorf("archiving an archived chat gave %+v %v", again, err)
	}

	if got := list(Filter{Archived: ArchivedLeftOut}); got != "glaze pots" {
		t.Errorf("leaving archived chats out lists %q", got)
	}
	if got := list(Filter{Archived: ArchivedOnly}); got != "kiln" {
		t.Errorf("archived chats only lists %q", got)
	}
	if got := list(Filter{}); got != "kiln glaze pots" {
		t.Errorf("every chat lists %q: the zero filter must count archived chats too", got)
	}
	if got := list(Filter{Starred: true, Archived: ArchivedLeftOut}); got != "" {
		t.Errorf("the starred chats that are not archived are %q: an archived chat is in neither Pinned nor Recents", got)
	}
	if got := list(Filter{Starred: true, Archived: ArchivedOnly}); got != "kiln" {
		t.Errorf("the starred archived chats are %q", got)
	}
	if _, err := List(a, Filter{Archived: "sometimes"}); !errors.Is(err, ErrInvalid) {
		t.Errorf("an unknown archived filter gave %v", err)
	}

	// A new message brings it back, at the top.
	say(t, a, kiln.ID, mustPath(t, a, kiln.ID), seam.RoleAssistant, "About eight hours, then a slow cool.")
	if c := mustGet(t, a, kiln.ID); c.Archived || !c.Starred {
		t.Errorf("after a new message the chat is %+v: it should be back, with its star", c)
	}
	if got := list(Filter{Archived: ArchivedLeftOut}); got != "kiln glaze pots" {
		t.Errorf("after a new message the list is %q", got)
	}

	// Bringing one back by hand.
	if _, err := Archive(a, pots.ID, true); err != nil {
		t.Fatal(err)
	}
	if c, err := Archive(a, pots.ID, false); err != nil || c.Archived {
		t.Errorf("unarchiving gave %+v %v", c, err)
	}

	// Fixed rule 1: another person's chat is not found, and nothing of
	// theirs is touched.
	if _, err := Archive(b, glaze.ID, true); !errors.Is(err, ErrNotFound) {
		t.Errorf("archiving another person's chat gave %v, want not found", err)
	}
	if mustGet(t, a, glaze.ID).Archived {
		t.Error("another person's call archived the chat")
	}
}

func mustGet(t *testing.T, s *tenant.Store, id string) Chat {
	t.Helper()
	c, err := Get(s, id)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// mustPath returns the id of the last message on the chat's current branch.
func mustPath(t *testing.T, s *tenant.Store, id string) int64 {
	t.Helper()
	path, err := Path(s, id)
	if err != nil || len(path) == 0 {
		t.Fatalf("the chat's branch is %v (%v)", path, err)
	}
	return path[len(path)-1].ID
}
