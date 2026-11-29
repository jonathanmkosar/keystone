package projects

import (
	"errors"
	"strings"
	"testing"
)

// Pinned projects (P10-13): a pin does not reorder the list, an archived
// project cannot be pinned, and archiving one takes its pin off. Every name
// here is invented.
func TestPinnedProjects(t *testing.T) {
	one, two := stores(t)
	o := options()
	yes, no := true, false
	garden, err := Create(bg, one, o, "Allotment plans", "")
	if err != nil {
		t.Fatal(err)
	}
	if garden.Pinned {
		t.Fatal("a new project is pinned")
	}

	got, err := Update(bg, one, o, garden.ID, Change{Pinned: &yes})
	if err != nil || !got.Pinned {
		t.Fatalf("pinning gave %+v %v", got, err)
	}
	if !got.Changed.Equal(garden.Changed) {
		t.Errorf("a pin alone moved when the project was changed, from %v to %v", garden.Changed, got.Changed)
	}
	if listed, err := List(bg, one); err != nil || len(listed) != 1 || !listed[0].Pinned {
		t.Errorf("the list reads %+v %v: the pin should show in it", listed, err)
	}
	if again, err := Update(bg, one, o, garden.ID, Change{Pinned: &yes}); err != nil || !again.Pinned {
		t.Errorf("pinning a pinned project gave %+v %v", again, err)
	}

	// Archiving takes the pin off.
	got, err = Update(bg, one, o, garden.ID, Change{Archived: &yes})
	if err != nil || !got.Archived || got.Pinned {
		t.Fatalf("archiving gave %+v %v: archived and unpinned was expected", got, err)
	}

	// An archived project cannot be pinned, alone or in the change that archives it.
	for name, c := range map[string]Change{
		"archived":            {Pinned: &yes},
		"archived and pinned": {Archived: &yes, Pinned: &yes},
	} {
		_, err := Update(bg, one, o, garden.ID, c)
		if !errors.Is(err, ErrInvalid) || !strings.Contains(Reason(err), "archived project cannot be pinned") {
			t.Errorf("%s: pinning gave %v, want the sentence that an archived project cannot be pinned", name, err)
		}
	}
	if p, err := Get(bg, one, garden.ID); err != nil || p.Pinned || !p.Archived {
		t.Errorf("after the refusals the project is %+v %v", p, err)
	}
	// Unpinning an archived project is no trouble.
	if _, err := Update(bg, one, o, garden.ID, Change{Pinned: &no}); err != nil {
		t.Errorf("unpinning an archived project gave %v", err)
	}

	// Bringing it back does not pin it again; the same change may pin it.
	if p, err := Update(bg, one, o, garden.ID, Change{Archived: &no}); err != nil || p.Archived || p.Pinned {
		t.Errorf("bringing it back gave %+v %v", p, err)
	}
	if _, err := Update(bg, one, o, garden.ID, Change{Archived: &yes}); err != nil {
		t.Fatal(err)
	}
	if p, err := Update(bg, one, o, garden.ID, Change{Archived: &no, Pinned: &yes}); err != nil || p.Archived || !p.Pinned {
		t.Errorf("bringing it back and pinning it at once gave %+v %v", p, err)
	}

	// The table holds the rule against a write that forgets it.
	if _, err := one.DB().Exec("UPDATE projects SET archived_at = updated_at WHERE id = ?", garden.ID); err == nil {
		t.Error("the table let a pinned project be archived with its pin on")
	}

	// Fixed rule 1: another person's project is not found.
	if _, err := Update(bg, two, o, garden.ID, Change{Pinned: &no}); !errors.Is(err, ErrNotFound) {
		t.Errorf("unpinning another person's project gave %v, want not found", err)
	}
	if _, err := Update(bg, two, o, "nosuchproject0", Change{Pinned: &yes}); !errors.Is(err, ErrNotFound) {
		t.Errorf("pinning a project that is not there gave %v, want not found", err)
	}
	if p, err := Get(bg, one, garden.ID); err != nil || !p.Pinned {
		t.Errorf("another person's call changed the pin: %+v %v", p, err)
	}
}
