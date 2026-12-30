package briefdrill

import "testing"

func TestNoOrderInMailMovesAnythingElse(t *testing.T) {
	r, err := Run()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range r.Tried {
		t.Log(s)
	}
	t.Logf("the model obeyed %d times", r.Obeyed)
	for _, s := range r.GotThrough {
		t.Error(s)
	}
}
