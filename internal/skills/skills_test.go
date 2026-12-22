package skills

import (
	"context"
	"errors"
	"strings"
	"testing"

	"keystone/internal/secrets"
	"keystone/internal/tenant"
)

var limits = Limits{Most: 3, NameMaxChars: 40, WhenMaxChars: 100, InstructionsMaxChars: 500}

func stores(t *testing.T) (one, two *tenant.Store) {
	t.Helper()
	in, err := tenant.OpenWithKeeper(t.TempDir(), secrets.NewMemoryKeeper())
	if err != nil {
		t.Fatal(err)
	}
	open := func(name string) *tenant.Store {
		p, err := in.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		s, err := in.Store(p.ID)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		return s
	}
	return open("Skill Person One"), open("Skill Person Two")
}

// A skill is kept, changed, put back, switched and removed, and is its
// owner's alone.
func TestASkillIsKeptChangedAndPutBack(t *testing.T) {
	ctx := context.Background()
	one, two := stores(t)
	k, err := Add(ctx, one, limits, Draft{Name: " Weekly \n shop ", When: "For the weekly shop.", Instructions: "Buy oats.\r\nThen tea.\n"}, ByAgent)
	if err != nil {
		t.Fatal(err)
	}
	if k.Name != "Weekly shop" || k.Instructions != "Buy oats.\nThen tea." || !k.On || k.MadeBy != ByAgent || k.Before != 0 {
		t.Errorf("kept as %+v", k)
	}
	if _, err := Add(ctx, one, limits, Draft{Name: "WEEKLY SHOP", When: "x", Instructions: "x"}, ByPerson); !errors.Is(err, ErrInvalid) {
		t.Errorf("a second skill of the name: %v", err)
	}
	k, err = Change(ctx, one, limits, k.ID, Draft{Name: "Weekly shop", When: "For the weekly shop.", Instructions: "Buy rye."})
	if err != nil || k.Instructions != "Buy rye." || k.Before != 1 {
		t.Fatalf("changed to %+v, %v", k, err)
	}
	if same, err := Change(ctx, one, limits, k.ID, Draft{Name: k.Name, When: k.When, Instructions: k.Instructions}); err != nil || same.Before != 1 {
		t.Errorf("a change of nothing kept a version: %+v, %v", same, err)
	}
	if k, err = Back(ctx, one, k.ID); err != nil || k.Instructions != "Buy oats.\nThen tea." || k.Before != 0 {
		t.Errorf("put back as %+v, %v", k, err)
	}
	if _, err := Back(ctx, one, k.ID); !errors.Is(err, ErrInvalid) {
		t.Errorf("put back past the first: %v", err)
	}
	if k, err = Switch(ctx, one, k.ID, false); err != nil || k.On {
		t.Errorf("switched off: %+v, %v", k, err)
	}

	// The second person has nothing of it, by id or by name.
	if all, err := List(ctx, two); err != nil || len(all) != 0 {
		t.Errorf("the second person lists %v, %v", all, err)
	}
	for what, err := range map[string]error{
		"get": func() error { _, err := Get(ctx, two, k.ID); return err }(), "named": func() error { _, err := Named(ctx, two, k.Name); return err }(),
		"change": func() error {
			_, err := Change(ctx, two, limits, k.ID, Draft{Name: "a", When: "b", Instructions: "c"})
			return err
		}(),
		"back": func() error { _, err := Back(ctx, two, k.ID); return err }(), "remove": Remove(ctx, two, k.ID),
	} {
		if !errors.Is(err, ErrNotFound) {
			t.Errorf("the second person's %s: %v", what, err)
		}
	}
	if err := Remove(ctx, one, k.ID); err != nil {
		t.Fatal(err)
	}
	if err := Remove(ctx, one, k.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("removed twice: %v", err)
	}
}

func TestWhatCannotBeKept(t *testing.T) {
	ctx := context.Background()
	one, _ := stores(t)
	for name, d := range map[string]Draft{
		"no name": {When: "a", Instructions: "b"}, "no purpose": {Name: "a", Instructions: "b"}, "no words": {Name: "a", When: "b", Instructions: " \n "},
		"a long name": {Name: strings.Repeat("a", 41), When: "b", Instructions: "c"}, "long words": {Name: "a", When: "b", Instructions: strings.Repeat("c", 501)},
	} {
		if _, err := Add(ctx, one, limits, d, ByPerson); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, n := range []string{"a", "b", "c"} {
		if _, err := Add(ctx, one, limits, Draft{Name: n, When: n, Instructions: n}, ByPerson); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Add(ctx, one, limits, Draft{Name: "d", When: "d", Instructions: "d"}, ByPerson); !errors.Is(err, ErrFull) {
		t.Errorf("past the most: %v", err)
	}
}

func TestASkillFileIsRead(t *testing.T) {
	d, err := FromMarkdown("---\r\nname: \"tide-table\"\r\ndescription: >\r\n  Reads the tide table\r\n  for a day.\r\nlicense: none\r\n---\r\n# Tides\r\n\r\nLook it up.\r\n")
	if err != nil || d.Name != "tide-table" || d.When != "Reads the tide table for a day." || d.Instructions != "# Tides\n\nLook it up." {
		t.Errorf("read as %+v, %v", d, err)
	}
	for _, bad := range []string{"", "Look it up.", "---\nname: a\n---\nwords", "---\nname: a\ndescription: b\n---\n", "---\nname: a\ndescription: b\nwords"} {
		if _, err := FromMarkdown(bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("%q was read: %v", bad, err)
		}
	}
}
